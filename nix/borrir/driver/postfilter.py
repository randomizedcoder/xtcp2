"""Classify borrIR findings whose shapes are known false positives.

classify() returns None for a finding that must stay in the review
queue, or a reason string for one of the adjudicated-FP shapes. The
rules key on IR-observable features (operands, callees, secondary
borrows), never on function names, so they keep working as the tree
moves. Anything unrecognized stays for review.

Ported from the frr harness (their nix/analysis/borrir/postfilter.py,
after their 2026-12-07 full-tree adjudication) with the FRR-specific
tables dropped: their REGISTRATION_SINKS and typesafe-iterator rules
classified FRR library shapes that do not exist in iproute2 or the
kernel. What is kept is generic C, and is expected to need its own
adjudication round for these two trees — the review queue is the
output, fp.txt/fpcount.txt are the working notes:

  E0004    const string literals and __func__ globals handed to
           read-only sinks (printf-family, strlcpy sources), and
           byval struct copies (a value, not a reference).
  E0003/E0006  the conflicting borrow is a getelementptr into an
           aggregate: the C nested-aggregate idiom (parent + embedded
           field, array cursors). memmove overlap is defined by the
           standard. memcpy overlap stays in review: that shape is
           worth reading by hand.
  E0007    leak-at-return, refuted by CFG path reasoning: the value
           is freed, escaped to a consuming callee, or NULL-guarded on
           every path from the allocation to the return. This engine is
           a full refutation, not a heuristic -- a finding stays in
           review when any real leak path remains possible.

           Two -O0 shapes need their own handling because borrIR
           itself does not follow a stack slot that is passed to a
           callee (it may be written through, posix_memalign style):
           a plain `T *w = alloc(); destroy(&w);` keeps the raw
           allocation live at return (its follow-slot analysis skips
           passed-on slots), and the C null guard tests the loaded
           slot, not the allocation register. The engine therefore
           extends the value chain with loads from a *dedicated* slot
           (every store to it stores a chain value or NULL), treats a
           frees-rule call taking that slot as the free itself, and
           only counts stores into NON-stack places as escapes: a store
           into a stack slot that is never handed to a frees-rule
           callee is exactly the leak this check exists to report.
  W0001    provenance lost via inttoptr: pointer-int round trips
           (hashing, comparison) -- informational.
"""

import re

from ownership import split_args


def _tok(c):
    """Regex for one IR identifier token: `%10` must not match inside
    `%.065` or `%100`, and `%` has no word boundary of its own."""
    return rf"(?<![\w.]){re.escape(c)}(?![\w.])"


def classify(d, ir, rules):
    """d: borrir diagnostic; ir: the annotated .ll text; rules: loaded
    ownership rules. Returns None (review) or a reason string."""
    code = d.get("code")
    span = (d.get("span") or {}).get("text", "").strip()
    fn = (d.get("function") or "").lstrip("@")
    secs = d.get("secondary") or []
    sec_all = " ".join((s.get("message") or "") + " "
                       + (s.get("span") or {}).get("text", "") for s in secs)
    if code == "E0004":
        return _e0004(d.get("message", ""), fn, span, sec_all)
    if code in ("E0003", "E0006"):
        try:
            fir = FnIr(ir if isinstance(ir, list) else ir.split("\n"), fn)
        except (KeyError, IndexError, RecursionError):
            fir = None
        if code == "E0003" and fir:
            found = _e0003_primary(fir, d.get("message", ""))
            if found:
                return found
        return _aggregate(span, sec_all, fir)
    if code == "E0007":
        return _e0007(d, ir, rules)
    if code == "W0001":
        # provenance lost via inttoptr: hash/compare pointer-int round trips
        # -- informational, nothing to fix
        return "inttoptr provenance note (informational)"
    return None


def _base(fn, reg, depth=0):
    """The object a register points into: walking constant-index
    getelementptrs and bitcasts (a subobject selector) up to 8 levels.
    Returns (base, went-through-gep): the register the chain starts
    from, and whether it selected into it. A phi is a merge, so it
    only counts when every incoming value traces to the same base
    with the same gep-ness."""
    if depth > 8 or not reg.startswith("%"):
        return None
    d0 = fn.defn(reg) or ""
    m = re.match(r"\s*" + re.escape(reg) + r" = getelementptr [^,]+, ptr (%[\w.]+), ", d0)
    if m:
        up = _base(fn, m.group(1), depth + 1)
        return up and (up[0], True)
    m = re.match(r"\s*" + re.escape(reg) + r" = bitcast ptr (%[\w.]+) to ptr\b", d0)
    if m:
        return _base(fn, m.group(1), depth + 1)
    m = re.match(r"\s*" + re.escape(reg) + r" = phi ptr (.*)$", d0.split(", !dbg")[0])
    if m:
        vals = re.findall(r"\[ (%[\w.]+),", m.group(1))
        if vals:
            ups = {_base(fn, v, depth + 1) for v in vals}
            return len(ups) == 1 and next(iter(ups))
    return (reg, False)


def _e0003_primary(fn, msg):
    """The two flagged arguments, one a subobject of the other: the
    parent + embedded-field idiom in the CALL arguments themselves
    (`helper(ctx, &ctx->field)` -- devlink's dl_argv_uint32_t(dl,
    &dl->flash.overwrite), the kernel's call_rcu(&obj->rcu, ...)),
    which borrIR reports as mutable aliasing but is deliberate C:
    the callee writes through the field selector while reading the
    parent. Also the same register passed twice (the intrusive-list
    head-as-node cast: __skb_queue_after(list, (struct sk_buff *)list,
    newsk)): the callee is written for that view."""
    m = re.search(r"`(%[\w.]+)` and `(%[\w.]+)` both alias", msg)
    if not m:
        return None
    if m.group(1) == m.group(2):
        return "same pointer passed twice (the intrusive-list head-as-node / API-view idiom)"
    a, b = _base(fn, m.group(1)), _base(fn, m.group(2))
    if not a or not b or a[0] != b[0]:
        return None
    if a[1] or b[1]:
        return ("parent + embedded-field arguments (call-site selector "
                "into the same object)")
    return None


def _e0004(msg, fn, span, sec_all):
    m = re.search(r"immutable borrow `(\S+)`", msg)
    operand = m.group(1) if m else ""
    # const globals and the phis of them (string literals, __func__,
    # policy tables, well-known constant arrays) into a callee whose
    # unannotated parameter borrIR models as mutable: the callee's own
    # signature is the missing knowledge, not a caller bug. borrIR's own
    # "is a immutable global" secondary is the proof -- a mutable
    # global handed to a borrows-annotated callee that mutates stays.
    if "is a immutable global" in sec_all:
        return "const global into an unannotated (mutable-modeled) parameter"
    # the function's own readonly parameter forwarded on to another
    # unannotated callee
    if "shared borrow" in sec_all \
            and re.search(r"readonly [^)]*" + re.escape(operand), sec_all):
        return "readonly parameter forwarded to an unannotated callee"
    if "byval(" in span and operand.startswith("%") \
            and re.search(_tok(operand), span):
        return "byval struct copy (value, not reference, semantics)"
    return None


def _aggregate(span, sec_all, fn=None):
    """E0003/E0006: the conflicting borrow is a getelementptr into an
    aggregate: parent + embedded-field access, array cursors, template
    self-copies -- the C nested-aggregate idiom."""
    callee = re.search(r"call \S+ @(llvm\.)?(memcpy|memmove|memset)(\.\w+)*\(", span)
    if callee:
        if callee.group(2) == "memmove":
            return "memmove: overlap defined by the standard (compaction)"
        if callee.group(2) == "memset":
            # zeroing the aggregate's own storage through a cursor
            # (memset(&buf[0], 0, sizeof(buf))): borrIR proved the alias,
            # so the write is the array itself, not an overlap hazard
            return "memset of the borrowed aggregate's own storage (self-clear)"
        # memcpy: the destination cursoring into the borrowed buffer
        # with a foreign source is the append idiom (addattr_l's tail
        # copy); source and destination both from the same buffer is a
        # real overlap, worth reading by hand
        if fn:
            args = re.findall(r"ptr (?:align \d+ )?(%[\w.]+)", span)
            if len(args) >= 2:
                db, sb = _base(fn, args[0]), _base(fn, args[1])
                if db and sb and db[0] != sb[0]:
                    return ("memcpy append into the borrowed buffer "
                            "(destination cursor, foreign source)")
        return None
    if "getelementptr" in sec_all:
        return "aggregate-field borrow (parent + embedded / cursor / self-copy)"
    return None


# ---- E0007: leak-at-return, refuted by CFG path reasoning ----

LABEL = re.compile(r"^(\d+|\w+):")
BR = re.compile(r"^br (?:label %(?P<l>\w+)|i1 (?P<c>%[\w.]+|true|false), "
                r"label %(?P<t>\w+), label %(?P<f>\w+))")
SWITCH = re.compile(r"^switch \S+ (%[\w.]+), label %(\w+) \[")
TERM = ("br ", "ret ", "switch ", "unreachable", "indirectbr")


class FnIr:
    """Blocks (label -> instructions + terminator) of one IR function.

    lineno fields are 1-based indexes into the whole .ll, matching
    borrIR's span.line."""

    def __init__(self, ir, name):
        pat = re.compile(rf"define .*@{re.escape(name)}\(")
        start = next((i for i, l in enumerate(ir) if pat.match(l)), None)
        if start is None:
            raise KeyError(name)
        end = start
        while not ir[end].startswith("}"):
            end += 1
        self.blocks, self.order = {}, []
        cur, curins = "__entry__", []
        self.blocks[cur] = {"ins": curins, "term": ""}
        self.order.append(cur)
        for off, l in enumerate(ir[start + 1: end]):
            if LABEL.match(l):
                if cur is not None:
                    self.blocks[cur]["ins"] = curins
                cur = LABEL.match(l).group(1)
                curins = []
                self.blocks[cur] = {"ins": curins, "term": ""}
                self.order.append(cur)
            elif l.lstrip().startswith(TERM):
                curins.append((start + 2 + off, l))
                self.blocks[cur]["term"] = l.lstrip()
                self.blocks[cur]["ins"] = list(curins)
                cur, curins = None, []
            elif cur is not None:
                curins.append((start + 2 + off, l))
        if cur is not None:
            self.blocks[cur]["ins"] = curins
        if not self.blocks["__entry__"]["ins"] and len(self.order) > 1:
            del self.blocks["__entry__"]  # function body starts with a label
            self.order = self.order[1:]

    def block_of(self, line):
        for b in self.order:
            if any(li == line for li, _ in self.blocks[b]["ins"]):
                return b
        return None

    def ins(self):
        for b in self.order:
            for li, l in self.blocks[b]["ins"]:
                yield li, l, b

    def defn(self, name):
        return next((l for li, l, b in self.ins()
                     if l.lstrip().startswith(f"{name} = ")), None)

    def place(self, reg):
        """('stable', KEY) for a stack slot with a constant field path:
        an alloca, a bitcast of one, or a constant getelementptr into
        one. KEY = (alloca, index, ...) is equal for the same field of
        the same local, so the gep emitted for `s.w = alloc()` matches
        the different gep emitted for `destroy(&s.w)`. ('stack', None)
        is somewhere inside a stack object but not a stable field
        (variable index): still the caller's frame, so a store there is
        not an escape. None: not a stack place at all (a parameter, a
        heap object, a global) -- including a gep of a pointer a local
        slot holds (`tab[i]` where tab is a local pointing into a heap
        array): the base must actually be an alloca before a store
        counts as into-the-frame."""
        path, variable = [], False
        for _ in range(8):
            d = self.defn(reg) or ""
            if re.match(rf"\s*{re.escape(reg)} = alloca\b", d):
                if variable:
                    return "stack", None
                return "stable", (reg, tuple(path))
            m = re.match(rf"\s*{re.escape(reg)} = bitcast ptr (%[\w.]+) to ptr\b", d)
            if m:
                reg = m.group(1)
                continue
            m = re.match(rf"\s*{re.escape(reg)} = getelementptr [^,]+, ptr (%[\w.]+), (.+?)\s*$",
                         d.split(", !dbg")[0])
            if m:
                idx = [x.strip() for x in m.group(2).split(",")]
                if not all(re.match(r"i\d+ -?\d+$", x) for x in idx):
                    variable = True
                else:
                    path = idx + path
                reg = m.group(1)
                continue
            return None
        return None

    def root(self, name):
        """The value a branch condition aliases: zext/trunc chains (bool
        parameters get widened and narrowed per use, so correlated
        guards compare under different SSA names)."""
        for _ in range(8):
            d = self.defn(name) or ""
            m = re.match(rf"\s*{re.escape(name)} = (?:zext|trunc) \w+ (%[\w.]+) to \w+", d)
            if not m:
                return name
            name = m.group(1)
        return name

    def null_guard(self, cond, hits):
        """'eq' or 'ne': how `br i1 cond` tests the chain against null,
        or None. The C `if (!p)` is lifted through xor/zext/sext chains
        before the branch (`%94 = icmp ne ptr %.0311, null` becomes
        `%95 = xor i1 %94, true`, zext, sext, `%100 = icmp ne i64
        %99, 0`), and each xor-with-true flips the polarity. The walk
        descends the lifting chain to the icmp, carrying the flip
        count."""
        name, flips = cond, 0
        for _ in range(10):
            d = (self.defn(name) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(name)} = icmp (eq|ne) \S+ "
                         rf"(%[\w.]+), (?:null|0)$", d)
            if m:
                if hits(m.group(2)):
                    pol = m.group(1)
                    return ("ne" if pol == "eq" else "eq") if flips % 2 else pol
                # the icmp re-tests a lifted boolean: descend into it
                name = m.group(2)
                continue
            m = re.match(rf"\s*{re.escape(name)} = xor i1 (%[\w.]+), true$", d)
            if m:
                name, flips = m.group(1), flips + 1
                continue
            m = re.match(rf"\s*{re.escape(name)} = (?:zext|trunc|sext) \S+ "
                         rf"(%[\w.]+) to \S+$", d)
            if m:
                name = m.group(1)
                continue
            return None
        return None


def _succs(term):
    """[(cond-or-None, outcome, label)] for a terminator; None = give up."""
    if term.startswith("unreachable"):
        return []
    m = BR.match(term)
    if m:
        if m.group("l"):
            return [(None, None, m.group("l"))]
        c = m.group("c")
        if c == "true":
            return [(None, None, m.group("t"))]
        if c == "false":
            return [(None, None, m.group("f"))]
        return [(c, True, m.group("t")), (c, False, m.group("f"))]
    m = SWITCH.match(term)
    if m:
        return [(None, None, l) for l in re.findall(r"label %(\w+)", term)]
    if term.startswith("ret ") or term.startswith("indirectbr"):
        return [] if term.startswith("ret ") else None
    return None


def _tok(c):
    """Regex for one IR identifier token: `%10` must not match inside
    `%.065` or `%100`, and `%` has no word boundary of its own."""
    return rf"(?<![\w.]){re.escape(c)}(?![\w.])"


def _dedicated_slots(fn, chain):
    """The stable stack places every store to which stores a chain value,
    NULL, or an error sentinel, at least one chain value: the -O0 local
    dedicated to this allocation (or the struct field of one). Loads
    from such a place are exact copies of the allocation, and a
    frees-rule call taking the place as its frees argument frees what it
    holds. The sentinel allowance is the kernel's `p = alloc(); ...;
    p = ERR_PTR(err); return p;` idiom: the stored inttoptr value is
    never the allocation, so the slot still holds the allocation exactly
    when it holds a chain value."""
    sentinels = set()
    for li, l, b in fn.ins():
        m = re.match(r"\s*(%[\w.]+) = inttoptr \S+ \S+ to ptr\b", l)
        if m:
            sentinels.add(m.group(1))
        m = re.match(r"\s*(%[\w.]+) = bitcast ptr (%[\w.]+) to ptr\b", l)
        if m and m.group(2) in sentinels:
            sentinels.add(m.group(1))
    stores = {}
    for li, l, b in fn.ins():
        sm = re.match(r"\s*store (?:volatile |atomic |release )*\S+ "
                    r"(%[\w.]+|null), ptr (@[\w.]+|%[\w.]+)", l)
        if not sm:
            continue
        p = fn.place(sm.group(2))
        if p and p[0] == "stable":
            stores.setdefault(p, []).append(sm.group(1))
    return {p for p, vals in stores.items()
            if any(v in chain for v in vals)
            and all(v in chain or v == "null" or v in sentinels
                    for v in vals)}


def _e0007(d, ir, rules):
    """Refute `owned allocation leaks at return` when the CFG proves the
    free, an escape, or the null path. Returns None when a real leak path
    (allocation live, unconsumed, to the return) stays possible."""
    lines = ir if isinstance(ir, list) else ir.split("\n")
    m = re.search(r"owned allocation `(%\S+)` leaks", d.get("message", ""))
    alloc = next((s for s in d.get("secondary") or []
                  if "acquired here" in (s.get("message") or "")), None)
    if not m or not alloc or not d.get("span"):
        return None
    value, alloc_line, ret_line = m.group(1), alloc["span"]["line"], d["span"]["line"]
    try:
        fn = FnIr(lines, (d.get("function") or "").lstrip("@"))
    except (KeyError, IndexError, RecursionError):
        return None
    b_alloc, b_ret = fn.block_of(alloc_line), fn.block_of(ret_line)
    if b_alloc is None or b_ret is None:
        return None

    # the value chain: the allocation plus the phis/selects/bitcasts of
    # it, plus loads from the dedicated slot it lives in (-O0 gives
    # every C local its own alloca). A slot is dedicated only when every
    # store to it stores a chain value or NULL, so a slot a callee may
    # rewrite (posix_memalign) never joins the chain. Both the chain and
    # the set of dedicated slots grow to a fixed point together: a load
    # of a slot can be stored into another slot, which then also holds
    # only chain values.
    chain, slot_places = {value}, set()
    changed = True
    while changed:
        changed = False
        for li, l, b in fn.ins():
            dm = re.match(r"\s*(%[\w.]+) = (?:phi|select|bitcast|ptrtoint|inttoptr)\b", l)
            if dm and dm.group(1) not in chain \
                    and any(re.search(_tok(c), l) for c in chain):
                chain.add(dm.group(1))
                changed = True
            lm = re.match(r"\s*(%[\w.]+) = load [^,]+, ptr (%[\w.]+)\b", l)
            if lm and lm.group(1) not in chain \
                    and fn.place(lm.group(2)) in slot_places:
                chain.add(lm.group(1))
                changed = True
            # a getelementptr of a chain value is a pointer into the
            # same allocation: borrIR's own provenance carries the root
            # through it, so a callee taking &item->list (the embedded
            # list_head of a hand-off) escapes the object, and the
            # stores into its fields mutate it
            gm = re.match(r"\s*(%[\w.]+) = getelementptr [^,]+, ptr (%[\w.]+), ", l)
            if gm and gm.group(2) in chain and gm.group(1) not in chain:
                chain.add(gm.group(1))
                changed = True
        new_places = _dedicated_slots(fn, chain)
        if new_places != slot_places:
            slot_places = new_places
            changed = True

    def hits(l):
        return any(re.search(_tok(c), l) for c in chain)

    # consuming uses: ownership-rule frees, escapes to callees that do
    # not borrow the argument, stores into non-stack places, and
    # frees-rule calls that take the dedicated slot (destroy(&w): the
    # callee frees what the slot holds)
    consumes = set()
    for li, l, b in fn.ins():
        if li == alloc_line:
            continue
        if re.match(r"\s*(?:%\S+ = )?(?:tail |musttail |notail )?call ", l):
            callee = re.search(r"@(\w+)\(", l)
            rule = callee and next(
                (r for r in rules if r["re"].match(callee.group(1))), None)
            args, _ = callee and split_args(l, callee.end()) or (None, 0)
            if not callee or args is None:
                continue
            for i, a in enumerate(args):
                am = re.search(r"(%[\w.]+)\s*$", a.strip())
                place = am and fn.place(am.group(1))
                if place in slot_places and rule and rule.get("frees") == i:
                    consumes.add(li)  # frees the pointee: destroy(&w)
                elif not hits(a):
                    continue
                elif rule and rule.get("frees") == i:
                    consumes.add(li)  # definite free
                elif rule and (rule.get("borrows") == "all"
                               or i in rule.get("borrows", [])):
                    pass  # callee only reads it
                else:
                    consumes.add(li)  # escape: the callee may keep or free it
        elif l.lstrip().startswith("store "):
            sm = re.match(r"\s*store (?:volatile |atomic |release )*\S+ "
                    r"(%[\w.]+|null), ptr (@[\w.]+|%[\w.]+)", l)
            if not sm:
                continue
            if sm.group(1) != "null" and sm.group(1) in chain \
                    and fn.place(sm.group(2)) is None:
                consumes.add(li)  # the chain value moves into a heap
                # object, a global, a caller's object: a hand-off
            # a stack slot is not an escape: the frame dies with the
            # function, and only the dedicated-slot destroy above frees
            # what it holds -- a slot that never reaches a frees-rule
            # callee is exactly the leak E0007 reports. A store INTO a
            # chain object (its fields) is a mutation, not a hand-off.
    # null guards: branches on an icmp eq/ne of the chain against null,
    # however deep the lifting chain hides it
    guard_cond = {}
    for b in fn.order:
        bm = re.match(r"br i1 (%[\w.]+),", fn.blocks[b]["term"] or "")
        if not bm:
            continue
        g = fn.null_guard(bm.group(1), hits)
        if g:
            guard_cond[bm.group(1)] = g

    # borrIR loses the root of an allocation returned through a phi that
    # also merges null (null guard + error return + success return): the
    # provenance of the merged value does not reach the root, and every
    # such function reports a leak at its ret. Returning the allocation
    # IS the hand-off -- borrIR accepts it for a plain `return p` -- so a
    # ret whose operand is a chain value hands it off on that path. At
    # -O0 clang merges all returns into one ret fed by a phi, so the
    # hand-off is per incoming edge: the value the phi yields for the
    # predecessor this path arrived from.
    rterm = (fn.blocks[b_ret]["term"] or "").split(",")[0].strip()
    rm = re.match(r"ret \S+ (%[\w.]+)$", rterm)
    ret_val = rm and rm.group(1)
    ret_for_pred = {}
    direct_hand = False
    if ret_val:
        d = (fn.defn(ret_val) or "").split(", !dbg")[0]
        pm = re.match(r"\s*" + re.escape(ret_val) + r" = phi ptr (.*)$", d)
        if pm:
            # a phi in the chain only means SOME incoming edge carries
            # the allocation: the hand-off is decided per edge
            for val, pred in re.findall(r"\[ ([^,]+), %(\w+) \]", pm.group(1)):
                ret_for_pred[pred] = val.strip() in chain
        else:
            direct_hand = ret_val in chain

    def hands_off_from(prev):
        if direct_hand:
            return True
        return ret_for_pred.get(prev, False)

    # DFS from the entry; consumption counting starts at the allocation.
    # Only paths that actually reach the allocation can leak it; a return
    # reached only without it (the value is NULL there) is not evidence.
    # Branch facts are keyed on the resolved root, so a guard re-tested
    # under a different SSA name (zext/trunc of a bool parameter) still
    # prunes the infeasible edge. A function with many independent
    # conditionals between the allocation and the return (tcp_show_info
    # and its tb[]/tcpi_* chain) blows the state cap: the facts are a
    # prune, never a widening, so falling back to plain reachability is
    # sound -- it explores a superset of the feasible paths, keeps the
    # path-local null reasoning, and only ever refutes less.
    def dfs(use_facts):
        LIMIT = 20000
        seen, ret_states = set(), []
        stack = [(fn.order[0], None, {}, False, False, False)]
        while stack:
            b, prev, facts, cons, null, passed = stack.pop()
            key = (b, cons, null, passed,
                   prev if b == b_ret else None,
                   tuple(sorted(facts.items())) if use_facts else ())
            if key in seen:
                continue
            seen.add(key)
            if len(seen) > LIMIT:
                return None  # too entangled: retry / leave for review
            for li, l in fn.blocks[b]["ins"]:
                if (b != b_alloc or li > alloc_line) and li in consumes:
                    cons = True
            if b == b_alloc:
                passed = True
            if b == b_ret:
                if passed:
                    ret_states.append((cons, null, hands_off_from(prev)))
                continue
            succs = _succs(fn.blocks[b]["term"])
            if succs is None:
                return None
            for cond, outcome, nb in succs:
                if nb not in fn.blocks:
                    continue
                root = cond and fn.root(cond) or cond
                if use_facts and root and root in facts \
                        and facts[root] != outcome:
                    continue  # contradicts a branch already taken
                nf = facts if not use_facts else dict(facts)
                if use_facts and root:
                    nf[root] = outcome
                nulled = null or (cond is not None and (
                    (guard_cond.get(cond) == "eq" and outcome)
                    or (guard_cond.get(cond) == "ne" and not outcome)))
                stack.append((nb, b, nf, cons, nulled, passed))
        return ret_states

    ret_states = dfs(True)
    if ret_states is None:
        ret_states = dfs(False)
    if ret_states is None:
        return None  # both passes entangled: leave for review

    if not ret_states:
        return "return is not reachable from the allocation (early exit past it)"
    if all(c or n or h for c, n, h in ret_states):
        if all(n for _, n, _ in ret_states):
            return "only reachable with the value NULL (OOM/null guard)"
        if all(h for _, _, h in ret_states):
            return "allocation is returned to the caller on every live path"
        return ("freed, escaped, returned or NULL on every path from the "
                "allocation (correlated guard, hand-off or consuming callee)")
    return None
