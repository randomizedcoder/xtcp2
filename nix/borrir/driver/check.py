"""borrIR (github:fzakaria/borrir) over the C files in a compilation database.

usage: check.py COMPILE_DB_DIR OUTPUT_DIR ROOTS_REGEX GENERATED_REGEX RULES_JSON
       check.py --files OUTPUT_DIR RULES_JSON FILE.c...

The driver is shared by the iproute2 and the kernel reports
(nix/borrir/{iproute2,kernel}.nix); it is generic C tooling: the
project-specific knowledge lives in the ownership.json rule set beside
it, and in postfilter.py's FP shapes.

Per file:
  clang -O0 -Xclang -disable-O0-optnone -gline-tables-only   one IR function per C function
  opt inferattrs, sroa, mem2reg, function-attrs              SSA, readonly/captures on libc calls
  ownership.annotate()                                       the rule set's alloc/free pairs
  borrir check --escape-on-call --assume-external-reads

Line tables map each diagnostic back to the C source. Writes:
  report.txt     file:line:col: severity: message (in fn) [code]
  detail.txt     the same findings with borrIR's secondary locations
  review.txt     the findings postfilter.py did not classify -- the queue
  fp.txt, fpcount.txt   findings classified as known-FP shapes, with reasons
  by-check.txt, count.txt, coverage.txt, failed.txt

The borrIR exit path is inherited from the frr harness this driver came
from (their nix/analysis/borrir), including the two non-default flags:
--escape-on-call (passing an owned pointer to a may-capture parameter
hands it over, so it is not a leak) and --assume-external-reads (a
no-body callee only reads the pointer arguments it does not free).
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

HERE = os.path.dirname(os.path.abspath(__file__))
PASSES = "-passes=inferattrs,function(sroa,mem2reg),cgscc(function-attrs)"

# Flags kept from each compile_commands entry. The iproute2 units are
# recorded by bear from a clang build and the kernel's by Kbuild itself
# (LLVM=1), so every flag in either database is clang-accepted as-is.
# Kept: include paths, defines, -std=, the -m codegen set, and the
# freestanding/-nostdinc/-fno-builtin trio the kernel passes (without
# -nostdinc clang's own include paths would shadow into the kernel's
# header set, which is not how the unit was built). Dropped: -c/-o,
# dependency generation, warnings, -g, -O, -f optimisation/pipeline
# flags (the pipeline above replaces them).
KEEP = re.compile(
    r"-[IDU].|-std=|-m\S+|-nostdinc|-ffreestanding|-fno-builtin\S*|-fms-extensions")
PAIRED = ("-I", "-D", "-U", "-isystem", "-iquote", "-include")
# codegen/debug-info options with a separate value argument that the -O0
# recompile must not inherit (-mllvm -enable-fs-discriminator=true and
# friends): skip the flag and the argument that follows it
SKIP_PAIRED = ("-mllvm",)
NODE = re.compile(r"^!(\d+) = (?:distinct )?!(DILocation|DISubprogram|DILexicalBlock\w*|DIFile)\((.*)\)$")


class Failed(Exception):
    pass


def keep_flags(argv):
    out, i = [], 0
    while i < len(argv):
        if argv[i] in SKIP_PAIRED:
            i += 2
        elif argv[i] in PAIRED:
            out += argv[i:i + 2]
            i += 1
        elif KEEP.match(argv[i]):
            out.append(argv[i])
        i += 1
    return out


def load_units(db_dir, roots, generated):
    """(rel, file, directory, flags), one per file.

    `rel` is the identity (root matching, report lines): the path under
    the database root. `file` is the path clang gets, run from that
    entry's `directory` -- iproute2's recursive make records a per-
    subdir directory with subdir-relative -I flags (-I../include), and
    the kernel's Kbuild runs everything from the root; both work. `roots`
    is a complete regex the caller composes (dirs become `dir/.*\\.c$`
    alternatives, single files `path\\.c$`), because the kernel scope
    mixes whole directories (net/sched) with individual files
    (net/core/rtnetlink.c)."""
    global DB_DIR
    DB_DIR = db_dir
    with open(os.path.join(db_dir, "compile_commands.json")) as fh:
        db = json.load(fh)
    units = {}
    for e in db:
        file = e["file"] if os.path.isabs(e["file"]) \
            else os.path.join(e["directory"], e["file"])
        rel = os.path.relpath(file, db_dir)
        if re.match(roots, rel) and not re.search(generated, rel):
            # bear writes "arguments"; the kernel's gen_compile_commands.py
            # writes a "command" shell string
            argv = e.get("arguments") or shlex.split(e["command"])
            units.setdefault(rel, (rel, file, e["directory"], keep_flags(argv[1:])))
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


DB_DIR = None  # set by load_units: findings' source paths are reported relative to it


def _src(lines, irline, rel, cwd):
    """(file, line, col) for an IR line. The debug info names files as
    clang saw them: absolute, or relative to the entry's compile
    directory (the recursive-make case). Both map back to a path under
    the database root, which is what the report lines use."""
    src = lines.source(irline)
    if not src:
        return (rel, 0, 0)
    if DB_DIR:
        f = src[0]
        if not os.path.isabs(f):
            f = os.path.normpath(os.path.join(cwd, f))
        if f.startswith(DB_DIR + os.sep):
            return (os.path.relpath(f, DB_DIR), src[1], src[2])
    return src


CALLBR_ONE = re.compile(
    r"^(\s*)(%\S+ = |)callbr (.*?) to label %(\w+) \[.*?\]\s*$")
CALLBR_TO = re.compile(r"^\s*to label %(\w+) \[(.*?)\]\s*(.*)$")


def _decallbr(line):
    """callbr line -> call line: rename the opcode and strip the `!`
    label constraints from the constraint string (the quoted string
    immediately before the operand list), which only a callbr may
    carry."""
    l = line.replace("callbr", "call", 1)
    return re.sub(r'(\"(?:[^\"\\]|\\.)*\")\(',
                 lambda m: m.group(1).replace("!", "") + "(",
                 l, count=1)


def fix_callbr(text):
    """Rewrite `callbr` (asm goto) into `call` + `br`: borrIR's parser
    does not know the instruction, and the kernel headers are full of
    asm goto (jump labels, static calls, instrumented atomics). The
    asm-goto edges become unreachable labels -- still parsed, never
    reached -- and the ordinary fallthrough becomes an explicit branch,
    so the CFG the checker walks is exactly the one without the
    asm-goto edges.

    LLVM's printer always puts the `to label %x [label %y...]` tail of a
    callbr on its own line (it can wrap again inside the target list),
    so the rewrite is: the callbr line minus `callbr`, the `!dbg` of the
    tail appended, and an explicit branch to the fallthrough label."""
    lines = text.split("\n")
    out, i = [], 0
    while i < len(lines):
        l = lines[i]
        m = CALLBR_ONE.match(l)
        if m:
            out.append(_decallbr(f"{m.group(1)}{m.group(2)}callbr {m.group(3)}"))
            out.append(f"{m.group(1)}br label %{m.group(4)}")
            i += 1
            continue
        if "callbr" in l and " to label " not in l:
            j = i + 1
            while j < len(lines) and not CALLBR_TO.match(lines[j]):
                j += 1
            if j >= len(lines):
                out.append(l)
                i += 1
                continue
            tail, k = lines[j], j + 1
            while "]" not in tail and k < len(lines):
                tail += " " + lines[k].strip()
                k += 1
            tm = CALLBR_TO.match(tail)
            if not tm:
                out.append(l)
                i += 1
                continue
            dbg = re.search(r"(!dbg !\d+)", tm.group(3))
            out.append(_decallbr(l)
                      + (f", {dbg.group(1)}" if dbg else ""))
            out.append(re.match(r"^(\s*)", l).group(1)
                       + f"br label %{tm.group(1)}")
            i = k
            continue
        out.append(l)
        i += 1
    return "\n".join(out)


def check_unit(unit, rules):
    rel, file, cwd, flags = unit
    with tempfile.TemporaryDirectory() as tmp:
        o0, ssa, ll = (os.path.join(tmp, n) for n in ("o0.ll", "ssa.ll", "final.ll"))
        run(["clang", "-S", "-emit-llvm", "-O0", "-Xclang", "-disable-O0-optnone",
             "-gline-tables-only", "-w", *flags, file, "-o", o0], cwd, "clang")
        run(["opt", PASSES, "-S", o0, "-o", ssa], cwd, "opt")
        with open(ssa) as fh:
            text = fix_callbr(fh.read())
        text = ownership.annotate(text, rules)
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
        src = _src(lines, d["span"]["line"], rel, cwd)
        extra = [(_src(lines, s["span"]["line"], rel, cwd), s["message"], s["span"]["text"].strip())
                 for s in d["secondary"]]
        reason = postfilter.classify(d, text.split("\n"), rules)
        out.append((src, d["severity"], d["code"], (d["function"] or "").lstrip("@"),
                    d["message"], d["span"].get("text", "").strip(), extra, reason))
    return out, res["functions_checked"]


def write(outdir, units, rules):
    os.makedirs(outdir, exist_ok=True)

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
    if sys.argv[1] == "--files":
        outdir, rules_path = sys.argv[2], sys.argv[3]
        files = sys.argv[4:]
        units = [(f, f, os.getcwd(), []) for f in files]
    else:
        db, outdir, roots, generated, rules_path = sys.argv[1:6]
        units = load_units(db, roots, generated)
    rules = ownership.load_rules(rules_path)
    write(outdir, units, rules)


if __name__ == "__main__":
    main()
