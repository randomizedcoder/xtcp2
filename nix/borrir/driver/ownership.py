"""Annotate textual LLVM IR with the target tree's ownership conventions.

borrIR knows the C allocator pairs (malloc/calloc/aligned_alloc/strdup/strndup
with free, realloc, fopen's fclose) but not the tree's own wrappers. The
rules file (nix/borrir/rules/*.json) lists them; each rule becomes attributes
borrIR reads:

  returns: "alloc"   ->  noalias on the declaration's return value
  returns: "true"    ->  "borrir.true" on the declaration: the callee's
                         false arm is a report path (list.h's
                         __list_add_valid_or_report), so a branch on its
                         result folds to the taken edge
  frees: N           ->  "borrir.free" on declaration parameter N
  readonly: [N]       ->  the real LLVM `readonly` parameter attribute on
                         declaration parameter N: the callee never writes
                         through it (the sysctl proc_do* handlers take the
                         table `const struct ctl_table *`), so a slot's
                         stored pointer survives a call over its address
  borrows: [N]|all   ->  "borrir.ref" on pointer arguments: not kept by the callee

`match` is a regex for the whole function name; rules are tried in file order
and the first match wins, so specific pairs must precede catch-alls. Only
declarations get alloc/free: a function defined in the TU is judged by its own
body. Borrows also go on the calls, which is where variadic arguments show up.
"""

import json
import re

_CALLEE = re.compile(r"@(\w+)\(")


def load_rules(path):
    with open(path) as fh:
        rules = json.load(fh)
    for r in rules:
        r["re"] = re.compile(f"(?:{r['match']})\\Z")
    return rules


def split_args(line, start):
    """(args, end) for the argument list opening just before `start`."""
    args, depth, cur, quoted = [], 0, start, False
    for i in range(start, len(line)):
        c = line[i]
        if c == '"':
            quoted = not quoted
        elif quoted:
            continue
        elif c in "([{<":
            depth += 1
        elif c in ")]}>":
            if depth == 0:
                args.append(line[cur:i])
                return args, i
            depth -= 1
        elif c == "," and depth == 0:
            args.append(line[cur:i])
            cur = i + 1
    return None, start


def _tag(arg, attr):
    s = arg.lstrip()
    pad = arg[:len(arg) - len(s)]
    if not s.startswith("ptr"):
        return arg
    return f'{pad}ptr "{attr}"{s[3:]}'


def _tag_real(arg, attr):
    """A real (unquoted) LLVM parameter attribute, e.g. `readonly`."""
    s = arg.lstrip()
    pad = arg[:len(arg) - len(s)]
    if not s.startswith("ptr") or re.match(rf"ptr\s+{attr}\b", s):
        return arg
    return f"{pad}ptr {attr}{s[3:]}"


def annotate_line(line, rules):
    declare = line.startswith("declare ")
    if not declare and not re.match(r"\s+(%\S+ = )?(tail |musttail |notail )?call ", line):
        return line
    m = _CALLEE.search(line)
    rule = m and next((r for r in rules if r["re"].match(m.group(1))), None)
    if not rule:
        return line
    args, end = split_args(line, m.end())
    if args is None:
        return line
    borrows = rule.get("borrows", [])
    readonlys = rule.get("readonly", [])
    for i, a in enumerate(args):
        if declare and rule.get("frees") == i:
            args[i] = _tag(a, "borrir.free")
        elif declare and i in readonlys:
            args[i] = _tag_real(a, "readonly")
        elif rule.get("frees") != i and (borrows == "all" or i in borrows):
            args[i] = _tag(a, "borrir.ref")
    line = line[:m.end()] + ",".join(args) + line[end:]
    if declare and rule.get("returns") == "alloc" and " noalias " not in line[:m.start()]:
        line = "declare noalias " + line[len("declare "):]
    elif declare and rule.get("returns") == "true" and '"borrir.true"' not in line[:m.start()]:
        line = 'declare "borrir.true" ' + line[len("declare "):]
    return line


def annotate(text, rules):
    return "\n".join(annotate_line(l, rules) for l in text.split("\n"))
