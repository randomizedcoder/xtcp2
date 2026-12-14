"""Annotate textual LLVM IR with a project's ownership conventions.

borrIR (github:fzakaria/borrir) knows the libc pairs natively (malloc,
calloc, strdup, realloc, free...), but neither iproute2 nor the kernel
uses free() for its own objects: skbs, json writers and kmem objects
have their own allocators and deallocators. ownership.json lists them;
each rule becomes attributes borrIR reads:

  returns: "alloc"   ->  noalias on the return value
  frees: N           ->  "borrir.free" on parameter N
  borrows: [N]|all   ->  "borrir.ref" on pointer arguments: not kept
                         (a read-only shared borrow)

`match` is a regex for the whole function name.

WHERE each annotation may go, decided empirically against borrir 1790d74
(the two experiments are in docs/netlink/borrir-scope.md):

  declare lines   all three annotations. A declaration is a cross-TU
                  callee: the attributes summarise the callee for every
                  caller in this module.
  call lines      borrows only. Tagging the argument at a call site
                  with borrir.ref makes the call a read, without
                  touching the callee's own report.
  define lines    frees and returns/alloc only. These matter because
                  the kernel's deallocators are plain static inline
                  wrappers (kfree_skb -> __kfree_skb, nlmsg_unicast ->
                  netlink_unicast): at -O0 clang emits them as internal
                  defines, so callers never see a declaration to tag.
                  Tagging the DEFINE propagates the free to every
                  caller (verified: the caller then gets E0002 for a
                  use-after-free while the wrapper's own body stays
                  clean), and noalias on a define's return marks every
                  call site's result as an owned allocation.
                  borrows must NOT go on defines: borrir.ref is
                  readonly+shared, and checking the define's own body
                  then flags its legitimate stores (E0004).

Only declarations get alloc/free when a declaration exists; a function
defined in the TU is judged by its own body.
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


def annotate_line(line, rules):
    declare = line.startswith("declare ")
    define = line.startswith("define ")
    if not declare and not define \
            and not re.match(r"\s+(%\S+ = )?(tail |musttail |notail )?call ", line):
        return line
    m = _CALLEE.search(line)
    rule = m and next((r for r in rules if r["re"].match(m.group(1))), None)
    if not rule:
        return line
    args, end = split_args(line, m.end())
    if args is None:
        return line
    borrows = rule.get("borrows", [])
    for i, a in enumerate(args):
        if declare and rule.get("frees") == i:
            args[i] = _tag(a, "borrir.free")
        elif define and rule.get("frees") == i:
            args[i] = _tag(a, "borrir.free")
        elif rule.get("frees") != i and not define \
                and (borrows == "all" or i in borrows):
            args[i] = _tag(a, "borrir.ref")
    line = line[:m.end()] + ",".join(args) + line[end:]
    alloc = rule.get("returns") == "alloc"
    if alloc and declare and " noalias " not in line[:m.start()]:
        line = "declare noalias " + line[len("declare "):]
    if alloc and define and re.match(r"define [^@(]*@", line) \
            and not re.match(r"define (?:[^@]* )?noalias ", line):
        line = re.sub(r"^define ", "define noalias ", line, count=1)
    return line


def annotate(text, rules):
    return "\n".join(annotate_line(l, rules) for l in text.split("\n"))
