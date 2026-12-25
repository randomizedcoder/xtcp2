"""borrIR (github:fzakaria/borrir) over the C files in a compilation database.

usage: check.py [--rules RULES.json] COMPILE_DB_DIR OUTPUT_DIR ROOTS_REGEX GENERATED_REGEX
       check.py --files [--rules RULES.json] OUTPUT_DIR FILE.c...

Per file:
  clang -O0 -Xclang -disable-O0-optnone -gline-tables-only   one IR function per C function
  opt inferattrs, sroa, mem2reg, function-attrs              SSA, readonly/captures on libc calls
  ownership.annotate()                                       the target's alloc/free pairs (rules)
  borrir check --escape-on-call --assume-external-reads

ROOTS_REGEX is a complete regex, not a directory list: it is re.match()ed
against the compile-DB file path relative to the DB directory, so one value
can select whole directories (^(?:net/core|net/sched)/[^/]+\\.c$) or single
file families (^net/ipv4/ipmr[a-z_]*\\.c$). DB entries may carry bear's
"arguments" list or the kernel gen_compile_commands.py "command" string
(shlex-split here). The same harness runs against iproute2 main and the
pinned net-next tree; see nix/borrir/roots.nix for what each run covers.

Line tables map each diagnostic back to the C source. Writes:
  report.txt     file:line:col: severity: message (in fn) [code]   (triage reads this)
  detail.txt     the same findings with borrIR's secondary locations
  review.txt     the findings postfilter.py did not classify -- the queue
  fp.txt, fpcount.txt   findings classified as known-FP shapes, with reasons
  by-check.txt, count.txt, coverage.txt, failed.txt
"""

import json
import os
import re
import shlex
import subprocess
import sys
import tempfile
from collections import Counter
from concurrent.futures import ThreadPoolExecutor

import ownership
import postfilter

PASSES = "-passes=inferattrs,function(sroa,mem2reg),cgscc(function-attrs)"
KEEP = re.compile(r"-[IDU].|-std=|-fms-extensions")
PAIRED = ("-I", "-D", "-U", "-isystem", "-iquote", "-include")
NODE = re.compile(r"^!(\d+) = (?:distinct )?!(DILocation|DISubprogram|DILexicalBlock\w*|DIFile)\((.*)\)$")


class Failed(Exception):
    pass


def keep_flags(argv):
    out, i = [], 0
    while i < len(argv):
        if argv[i] in PAIRED:
            out += argv[i:i + 2]
            i += 1
        elif KEEP.match(argv[i]):
            out.append(argv[i])
        i += 1
    return out


def load_units(db_dir, roots, generated):
    """(report_name, path, directory, flags), one per file.

    `path` is the file relative to the entry's own `directory` (bear records
    `iproute2/tc/tc.c` against `.../tc` for iproute2's recursive make, and
    `net/core/rtnetlink.c` against the kernel build dir for the kernel DB);
    `report_name` stays relative to the DB root so report.txt reads
    repo-relative either way.
    """
    with open(os.path.join(db_dir, "compile_commands.json")) as fh:
        db = json.load(fh)
    units = {}
    for e in db:
        rel = os.path.relpath(e["file"], db_dir)
        if re.match(roots, rel) and not re.search(generated, rel):
            argv = e.get("arguments") or shlex.split(e["command"])
            units.setdefault(rel, (rel, os.path.relpath(e["file"], e["directory"]),
                                   e["directory"], keep_flags(argv[1:])))
    return [units[k] for k in sorted(units)]


class Lines:
    """IR line -> (file, line, col) of the C source, from the !dbg metadata."""

    def __init__(self, text):
        self.ir = text.split("\n")
        self.nodes = {}
        for l in self.ir:
            m = NODE.match(l)
            if m:
                self.nodes[m.group(1)] = m.group(3)

    def _field(self, node, name):
        m = re.search(rf'\b{name}: (?:!(\d+)|"([^"]*)"|(\d+))', self.nodes.get(node, ""))
        return m and next(g for g in m.groups() if g is not None)

    def source(self, irline):
        m = re.search(r"!dbg !(\d+)", self.ir[irline - 1])
        # no location of its own (e.g. an argument): the enclosing function's
        n = irline
        while not m and n > 0:
            n -= 1
            if self.ir[n - 1].startswith("define "):
                m = re.search(r"!dbg !(\d+)", self.ir[n - 1])
                break
        if not m:
            return None
        loc = m.group(1)
        line, col = self._field(loc, "line"), self._field(loc, "column")
        owner = self._field(loc, "file") and loc or self._field(loc, "scope")
        f = owner and self._field(owner, "file")
        name = f and self._field(f, "filename")
        if not name or not line:
            return None
        return os.path.normpath(name), int(line), int(col or 1)


def run(cmd, cwd, what):
    r = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=600)
    if r.returncode:
        err = next((l for l in r.stderr.splitlines() if "error" in l), r.stderr[-200:])
        raise Failed(f"{what}: {err.strip()}")
    return r.stdout


_CALLBR = re.compile(r"(\s*(?:%\S+ = )?)callbr (.*) to label %\S+(?: \[[^\]]*\])?(,?.*)$")
_CALLBR_CONT = re.compile(r"^\s*to label ")


def uncallbr(text):
    """Rewrite `callbr` (clang's asm goto) as a plain `call`.

    The kernel's static keys, ftrace sites and jump labels all emit asm goto,
    which clang lowers to callbr — printed across two lines, the second
    starting `to label`, which borrir's textual parser reads as an unknown
    instruction. The goto targets carry no ownership meaning (the asm never
    moves the caller's pointers in a way borrIR models), so the callbr
    becomes the fall-through call and the branch labels are dropped. A
    no-op on code without asm goto, e.g. the iproute2 target.
    """
    lines = text.split("\n")
    for i, line in enumerate(lines):
        if _CALLBR_CONT.match(line) and i > 0:
            lines[i - 1] += " " + line.strip()
            lines[i] = ""
    for i, line in enumerate(lines):
        if "callbr" not in line:
            continue
        m = _CALLBR.match(line)
        lines[i] = m and f"{m.group(1)}call {m.group(2)}{m.group(3)}".rstrip() or line
    return "\n".join(lines)


def check_unit(unit, rules):
    rel, path, cwd, flags = unit
    with tempfile.TemporaryDirectory() as tmp:
        o0, ssa, ll = (os.path.join(tmp, n) for n in ("o0.ll", "ssa.ll", "final.ll"))
        run(["clang", "-S", "-emit-llvm", "-O0", "-Xclang", "-disable-O0-optnone",
             "-gline-tables-only", "-w", *flags, path, "-o", o0], cwd, "clang")
        run(["opt", PASSES, "-S", o0, "-o", ssa], cwd, "opt")
        with open(ssa) as fh:
            text = ownership.annotate(uncallbr(fh.read()), rules)
        with open(ll, "w") as fh:
            fh.write(text)
        r = subprocess.run(["borrir", "check", "--format", "json", "--escape-on-call",
                            "--assume-external-reads", ll],
                           capture_output=True, text=True, timeout=1800)
        try:
            res = json.loads(r.stdout)
        except ValueError:
            raise Failed(f"borrir: {(r.stderr or r.stdout)[-200:].strip()}")
    if isinstance(res, list):
        res = res[0]
    lines, out = Lines(text), []
    for d in res["diagnostics"]:
        if d["code"] == "E0000":
            raise Failed(f"borrir parse: {d['message']}: {d['span'].get('text', '').strip()[:150]}")
        src = lines.source(d["span"]["line"]) or (rel, 0, 0)
        extra = [(lines.source(s["span"]["line"]), s["message"], s["span"]["text"].strip())
                 for s in d["secondary"]]
        reason = postfilter.classify(d, text.split("\n"), rules)
        out.append((src, d["severity"], d["code"], (d["function"] or "").lstrip("@"),
                    d["message"], d["span"].get("text", "").strip(), extra, reason))
    return out, res["functions_checked"]


def write(outdir, units, rules):
    def one(u):
        try:
            return u, check_unit(u, rules), None
        except (Failed, subprocess.TimeoutExpired) as e:
            return u, None, str(e).replace("\n", " ")

    jobs = int(os.environ.get("NIX_BUILD_CORES") or 0) or os.cpu_count() or 4
    found, failed, functions = {}, [], 0
    with ThreadPoolExecutor(max_workers=jobs) as pool:
        for u, res, err in pool.map(one, units):
            if err:
                failed.append(f"{u[0]}: {err}")
                continue
            functions += res[1]
            for (f, line, col), sev, code, fn, msg, ir, extra, reason in res[0]:
                key = f"{f}:{line}:{col}: {sev}: {msg} (in {fn}) [{code}]"
                body = f"    {ir}\n" + "".join(
                    f"    {'%s:%d' % s[:2] if s else '?'}: {m}\n        {t}\n" for s, m, t in extra)
                found.setdefault(key, (code, body, reason))

    def emit(name, lines):
        with open(os.path.join(outdir, name), "w") as fh:
            fh.writelines(l + "\n" for l in lines)

    keys = sorted(found)
    emit("report.txt", keys)
    emit("detail.txt", [f"{k}\n{found[k][1]}" for k in sorted(keys, key=lambda k: (found[k][0], k))])
    emit("by-check.txt", [f"{n:6} {c}" for c, n in sorted(Counter(found[k][0] for k in keys).items())])
    emit("count.txt", [str(len(keys))])
    emit("failed.txt", failed)
    emit("review.txt", [k for k in keys if not found[k][2]])
    emit("fp.txt", [f"{k} [fp: {found[k][2]}]" for k in keys if found[k][2]])
    emit("fpcount.txt", [f"{n:6} {r}" for r, n in sorted(
        Counter(found[k][2] for k in keys if found[k][2]).items(), key=lambda x: -x[1])])
    emit("coverage.txt", [f"  files={len(units)} checked={len(units) - len(failed)} "
                          f"failed={len(failed)} functions={functions}",
                          f"  findings={len(keys)} review={sum(1 for k in keys if not found[k][2])} "
                          f"fp-classified={sum(1 for k in keys if found[k][2])}"])
    for n in ("coverage.txt", "by-check.txt"):
        print(open(os.path.join(outdir, n)).read(), end="")
    if units and len(failed) == len(units):
        sys.exit(f"no file could be checked; first: {failed[0]}")


def main():
    args = sys.argv[1:]
    rules_path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "ownership.json")
    if "--rules" in args:
        i = args.index("--rules")
        rules_path = args[i + 1]
        del args[i:i + 2]
    rules = ownership.load_rules(rules_path)
    if args and args[0] == "--files":
        outdir = args[1]
        units = [(f, f, os.getcwd(), []) for f in args[2:]]
    else:
        db, outdir, roots, generated = args[0:4]
        units = load_units(db, roots, generated)
    write(outdir, units, rules)


if __name__ == "__main__":
    main()
