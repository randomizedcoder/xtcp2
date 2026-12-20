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
            found = _e0003_primary(fir, d.get("message", ""),
                                   ir if isinstance(ir, str) else "\n".join(ir))
            if found:
                return found
        return _aggregate(span, sec_all, fir)
    if code == "E0005":
        return _e0005(d, ir, rules)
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


def _bases(fn, reg, depth=0):
    """The set of (base, went-through-gep) a register may point into: the
    plural of _base, kept separate so a phi whose incoming values reach
    DIFFERENT bases (a conditional field selector: rpc_new_client's
    `timeout = args->timeout ? : &clnt->cl_timeout_default`) still
    reports every base it can reach. Same walk, sets all the way down."""
    if depth > 8 or not reg.startswith("%"):
        return None
    d0 = fn.defn(reg) or ""
    m = re.match(r"\s*" + re.escape(reg) + r" = getelementptr [^,]+, ptr (%[\w.]+), ", d0)
    if m:
        up = _bases(fn, m.group(1), depth + 1)
        return up and {(b[0], True) for b in up}
    m = re.match(r"\s*" + re.escape(reg) + r" = bitcast ptr (%[\w.]+) to ptr\b", d0)
    if m:
        return _bases(fn, m.group(1), depth + 1)
    m = re.match(r"\s*" + re.escape(reg) + r" = phi ptr (.*)$", d0.split(", !dbg")[0])
    if m:
        vals = re.findall(r"\[ (%[\w.]+),", m.group(1))
        if vals:
            out = set()
            for v in vals:
                up = _bases(fn, v, depth + 1)
                if up:
                    out |= up
            return out or None
    return {(reg, False)}


def _e0003_primary(fn, msg, ir=""):
    """The two flagged arguments, one a subobject of the other: the
    parent + embedded-field idiom in the CALL arguments themselves
    (`helper(ctx, &ctx->field)` -- devlink's dl_argv_uint32_t(dl,
    &dl->flash.overwrite), the kernel's call_rcu(&obj->rcu, ...)),
    which borrIR reports as mutable aliasing but is deliberate C:
    the callee writes through the field selector while reading the
    parent. Also the same pointer passed twice (the intrusive-list
    head-as-node cast: __skb_queue_after(list, (struct sk_buff *)list,
    newsk)): the callee is written for that view."""
    m = re.search(r"`([@%][\w.]+)` and `([@%][\w.]+)` both alias", msg)
    if not m:
        return None
    if m.group(1) == m.group(2):
        # the same SSA value (or the same global) in two arguments. A
        # global is only safe to classify when it is immutable: a
        # mutable global in two mutable-modeled parameters is a real
        # aliasing report
        if m.group(1).startswith("@"):
            gd = next((l for l in ir.split("\n")
                       if l.startswith(m.group(1) + " = ")), "")
            if "constant" not in gd:
                return None
        return ("same pointer passed twice (the intrusive-list head-as-node "
                "/ API-view idiom)")
    # two loads of the same stack slot are the same value at one call
    # site (the API-view idiom: setacls(inode, acl, acl))
    la = re.match(r"\s*" + re.escape(m.group(1)) + r" = load [^,]+, ptr (%[\w.]+)\b",
                  fn.defn(m.group(1)) or "")
    lb = re.match(r"\s*" + re.escape(m.group(2)) + r" = load [^,]+, ptr (%[\w.]+)\b",
                  fn.defn(m.group(2)) or "")
    if la and lb and fn.place(la.group(1)) is not None \
            and fn.place(la.group(1)) == fn.place(lb.group(1)):
        return ("same pointer passed twice (the intrusive-list head-as-node "
                "/ API-view idiom)")
    a, b = _base(fn, m.group(1)), _base(fn, m.group(2))
    if a and b and a[0] == b[0] and (a[1] or b[1]):
        return ("parent + embedded-field arguments (call-site selector "
                "into the same object)")
    # a conditional selector (phi) that reaches the other argument's
    # base on SOME incoming edge: borrIR proved the alias on this
    # path, and that edge is the parent + embedded-field idiom
    sa, sb = _bases(fn, m.group(1)), _bases(fn, m.group(2))
    if sa and sb:
        for x in sa:
            for y in sb:
                if x[0] == y[0] and (x[1] or y[1]):
                    return ("parent + embedded-field arguments (call-site selector "
                            "into the same object)")
        # ... or both select the same whole object (nfs3_set_acl's
        # dfacl == acl through the retry/error phis: setacls(inode,
        # acl, acl) is the deliberate same-pointer call)
        for x in sa:
            for y in sb:
                if x[0] == y[0] and not x[1] and not y[1]:
                    return ("same pointer passed twice (the intrusive-list head-as-node "
                            "/ API-view idiom)")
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
    # unannotated callee (readnone is the same promise, stronger)
    if "shared borrow" in sec_all \
            and re.search(r"(?:readonly|readnone) [^)]*" + re.escape(operand), sec_all):
        return "readonly parameter forwarded to an unannotated callee"
    if "byval(" in span and operand.startswith("%") \
            and re.search(_tok(operand), span):
        return "byval struct copy (value, not reference, semantics)"
    return None


def _swap_group(fn, args):
    """The flagged memcpy is the array<-array leg of a compiler-
    generated three-memcpy swap(): the other two legs copy through one
    stack temp -- fill (temp <- a), this copy (a <- b), drain (b <-
    temp) -- in a tight instruction window, both flagged operands
    sharing a base object."""
    db, sb = _base(fn, args[0]), _base(fn, args[1])
    if not db or not sb or db[0] != sb[0]:
        return False
    flagged = next((li for li, l, b in fn.ins()
                    if re.search(_tok(args[0]), l) and re.search(_tok(args[1]), l)
                    and "@llvm.memcpy" in l), None)
    if flagged is None:
        return False
    dst_src = {}
    for li, l, b in fn.ins():
        m = re.match(r"\s*call \S+ @llvm\.memcpy[\w.]*\("
                     r"ptr (?:align \d+ )?(%[\w.]+), ptr (?:align \d+ )?(%[\w.]+)", l)
        if m:
            dst_src[li] = (m.group(1), m.group(2))
    for l1, (d1, s1) in dst_src.items():
        if not (flagged - 40 < l1 < flagged):
            continue
        if not re.match(rf"\s*{re.escape(d1)} = alloca\b", fn.defn(d1) or ""):
            continue
        for l2, (d2, s2) in dst_src.items():
            if flagged < l2 < flagged + 40 and s2 == d1:
                return True
    return False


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
        # real overlap, worth reading by hand -- except two shapes:
        if fn:
            args = re.findall(r"ptr (?:align \d+ )?(%[\w.]+)", span)
            if len(args) >= 2:
                # (1) destination and source are the same place: the
                # compiler-emitted struct self-assignment
                # (COMPLETION_INITIALIZER_ONSTACK materialises as
                # memcpy(&c, &c, sizeof(c)) after init_completion)
                pa, pb = fn.place(args[0]), fn.place(args[1])
                if args[0] == args[1] or (pa and pa == pb):
                    return ("memcpy self-assignment (the same aggregate both "
                            "sides, a compiler-emitted struct copy)")
                # (2) the compiler-generated swap(): three memcpys
                # through one stack temp, of which this is the
                # element-for-element copy (sort_pacl_range's
                # swap(pacl->a_entries[i], pacl->a_entries[i+1]))
                if _swap_group(fn, args):
                    return ("memcpy swap group (the compiler-generated swap "
                            "of two aggregates through a stack temp)")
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
        self._define = ir[start]
        self.name = name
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

    def params(self):
        """All parameter registers of this function, in call order (the
        define line's list, split on top-level commas; each parameter
        spec ends with its %name)."""
        if not hasattr(self, "_params"):
            d = self._define
            inner = d[d.index("(") + 1: d.rindex(")")]
            self._params = [p.strip().split(" ")[-1]
                            for p in inner.split(", ")] if inner.strip() else []
        return self._params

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


    def err_guard(self, cond, hits):
        """True/False when `br i1 cond` tests that a chain value is NOT
        a real allocation: True means the condition's TRUE edge has the
        value in the not-allocated band. Two kernel spellings: IS_ERR(x)
        is `(unsigned long)x >= (unsigned long)-MAX_ERRNO` (`uge i64
        (ptrtoint chainval), -4095`, older trees -4096; an alloc-rule
        callee returning ERR_PTR has not allocated on that path, and a
        pure allocator cannot return an error pointer at all), and
        ZERO_OR_NULL_PTR(x) is `(unsigned long)x <= (unsigned
        long)ZERO_SIZE_PTR` (`ule i64 ..., 16` — the cast dance prints as
        a ptrtoint-of-inttoptr constant expression; NULL and the
        zero-size sentinel band are not allocations). Both reached
        through the same lifting chains as the null guard."""
        name, flips = cond, 0
        for _ in range(10):
            d = (self.defn(name) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(name)} = icmp (uge|ult) i\d+ "
                         rf"(%[\w.]+), (-4095|-4096)$", d)
            if m:
                if not self._ptr_hits(m.group(2), hits):
                    return None
                err_on_true = m.group(1) == "uge"
                return (err_on_true if flips % 2 == 0 else not err_on_true)
            m = re.match(rf"\s*{re.escape(name)} = icmp (ule|ugt) i\d+ "
                         rf"(%[\w.]+), (16|ptrtoint \(ptr inttoptr "
                         rf"\(i64 16 to ptr\) to i64\))$", d)
            if m:
                if not self._ptr_hits(m.group(2), hits):
                    return None
                err_on_true = m.group(1) == "ule"
                return (err_on_true if flips % 2 == 0 else not err_on_true)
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

    def _ptr_hits(self, x, hits):
        """x is (a widening of) the ptrtoint of a value hits() accepts."""
        for _ in range(4):
            d = (self.defn(x) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(x)} = ptrtoint ptr (%[\w.]+) to i\d+$", d)
            if m:
                return hits(m.group(1))
            m = re.match(rf"\s*{re.escape(x)} = (?:zext|sext|trunc) \S+ (%[\w.]+) to \S+$", d)
            if m:
                x = m.group(1)
                continue
            return False
        return False

    def fact_key(self, cond):
        """(key, positive) for a branch condition that tests one plain
        equality, so that `ne %x, -11` at one branch and `eq %x, -11`
        at another share a fact and a path taking both is caught as
        contradictory (cache_do_upcall's `ret != -EAGAIN` then `ret ==
        -EAGAIN`). key = (lhs, rhs, "eq") with register operands
        normalised; positive: the condition's truth equals the key's.
        None for anything else -- the DFS then keys on the raw
        condition register, as before."""
        name, flips = cond, 0
        for _ in range(10):
            d = (self.defn(name) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(name)} = icmp (eq|ne) (\S+) "
                         rf"(%[\w.]+|-?\d+|null|@[\w.]+), (\S+)$", d)
            if m:
                lhs, rhs = m.group(3), m.group(4)
                if lhs.startswith("%") and rhs.startswith("%") and rhs < lhs:
                    lhs, rhs = rhs, lhs
                positive = (m.group(1) == "eq") if flips % 2 == 0 \
                    else (m.group(1) == "ne")
                return ((lhs, rhs, "eq"), positive)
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

    def param_path(self, reg):
        """(param, constant-path) when reg selects into a pointer
        PARAMETER of this function; None for stack, heap or global
        bases. The mirror of place() for caller-owned storage."""
        path = []
        for _ in range(8):
            if reg in self.params():
                return (reg, tuple(path))
            d = (self.defn(reg) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(reg)} = bitcast ptr (%[\w.]+) to ptr\b", d)
            if m:
                reg = m.group(1)
                continue
            m = re.match(rf"\s*{re.escape(reg)} = getelementptr [^,]+, ptr (%[\w.]+), (.+?)\s*$", d)
            if m:
                idx = [x.strip() for x in m.group(2).split(",")]
                if not all(re.match(r"i\d+ -?\d+$", x) for x in idx):
                    return None
                path = idx + path
                reg = m.group(1)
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


def _nzpath(path):
    """A struct-field path with the gep leading zeros stripped: a
    chained `&a->b->c` emits one leading i32 0 per hop while a flat
    gep emits one for the whole chain, so (0,2,0,1) and (0,2,1) are
    the same field (rsi.in_token.data). Stripping every zero component
    makes the two spellings equal; an array index of literal 0 would
    merge with the selector, which only makes the match stricter per
    side, never looser."""
    return tuple(x for x in path if x != "i32 0")


def _module_releases(lines, callee, caller_fn, arg_place, arg_index,
                     slot_places, rules):
    """The caller hands a stack aggregate (arg_place = (alloca, path))
    to a same-module static that frees one of the caller's dedicated
    slots inside it: for each slot on the same alloca whose path the
    argument's path prefixes, the callee must release the remaining
    constant suffix, relative to its own parameter arg_index."""
    alloca, qpath = arg_place[1][0], _nzpath(arg_place[1][1])
    try:
        g = FnIr(lines, callee)
    except (KeyError, IndexError, RecursionError):
        return False
    if arg_index >= len(g.params()):
        return False
    for slot in slot_places:
        if slot[0] != 'stable' or slot[1][0] != alloca:
            continue
        p = _nzpath(slot[1][1])
        if p[:len(qpath)] != qpath:
            continue
        suffix = p[len(qpath):]
        if _releases(g, arg_index, suffix, rules, lines, set()):
            return True
    return False


def _releases(fn, arg_index, suffix, rules, lines, seen, depth=0):
    """Does this same-module function free `param[arg_index] + suffix`
    on every path -- directly (a load of the gep into a frees-rule
    call) or by handing a further constant-path gep to another
    same-module function (rsc_free -> free_svc_cred)? The direct leg
    must be unconditional: a frees-rule call skipped on some path
    proves nothing."""
    if depth > 3 or fn.name in seen:
        return False
    base = fn.params()[arg_index] if arg_index < len(fn.params()) else None
    if not base or not re.match(r"%\w+$", base):
        return False
    suffix = list(x for x in suffix if x != "i32 0")
    direct = []
    for li, l, b in fn.ins():
        m = re.match(r"\s*(?:%\S+ = )?call [^@]*@(\w+)\(", l)
        if not m:
            continue
        rule = next((r for r in rules if r["re"].match(m.group(1))), None)
        if not rule or "frees" not in rule:
            continue
        args, _ = split_args(l, l.index("(", l.index("@")) + 1)
        want = _gep_of(fn, base, suffix)
        if args is None:
            continue
        for a in args:
            am = re.search(r"(%[\w.]+)\s*$", a.strip())
            if not am or not want:
                continue
            if re.match(r"\s*" + re.escape(am.group(1))
                        + r" = load [^,]+, ptr " + re.escape(want) + r"\b",
                        fn.defn(am.group(1)) or ""):
                direct.append(b)
    for b in direct:
        if _on_every_path(fn, b):
            return True
    # transitive: a further gep into the same parameter handed to
    # another same-module function that releases the rest
    for li, l, b in fn.ins():
        m = re.match(r"\s*(?:%\S+ = )?call [^@]*@(\w+)\(", l)
        if not m:
            continue
        callee = m.group(1)
        if not re.search(rf"^define .*@{re.escape(callee)}\(", "\n".join(lines), re.M):
            continue
        args, _ = split_args(l, l.index("(", l.index("@")) + 1)
        if args is None:
            continue
        for j, a in enumerate(args):
            am = re.search(r"(%[\w.]+)\s*$", a.strip())
            if not am:
                continue
            sub = _const_gep_path(fn, am.group(1), base)
            if sub is not None:
                sub = list(x for x in sub if x != "i32 0")
            if sub is None or len(sub) > len(suffix) or suffix[:len(sub)] != sub:
                continue
            try:
                g = FnIr(lines, callee)
            except (KeyError, IndexError, RecursionError):
                continue
            if _releases(g, j, suffix[len(sub):], rules, lines,
                         seen | {fn.name}, depth + 1):
                return True
    return False


def _const_gep_path(fn, reg, base):
    """The constant index path of reg relative to base, or None."""
    path = []
    for _ in range(8):
        if reg == base:
            return path
        d = (fn.defn(reg) or "").split(", !dbg")[0]
        m = re.match(r"\s*" + re.escape(reg)
                     + r" = getelementptr [^,]+, ptr (%[\w.]+), (.+?)\s*$", d)
        if not m:
            return None
        idx = [x.strip() for x in m.group(2).split(",")]
        if not all(re.match(r"i\d+ -?\d+$", x) for x in idx):
            return None
        path = idx + path
        reg = m.group(1)
    return None


def _gep_of(fn, base, suffix):
    """The register holding gep(base, suffix), if one exists: the path
    may be spelled as one flat gep or as a chain of geps (rsi_free's
    `rsii->in_token.data` is gep(gep(param, 0, 2), 0, 1)), compared
    zero-stripped per _nzpath."""
    want = tuple(x for x in suffix if x != "i32 0")
    for li, l, b in fn.ins():
        m = re.match(r"\s*(%[\w.]+) = getelementptr [^,]+, ptr (%[\w.]+), (.+?)\s*$",
                     l.split(", !dbg")[0])
        if not m:
            continue
        p = _const_gep_path(fn, m.group(1), base)
        if p is None:
            continue
        if tuple(x for x in p if x != "i32 0") == want:
            return m.group(1)
    return None


def _on_every_path(fn, block):
    """Is `block` passed on every path from the function entry to any
    ret? (Dominance of all returns, checked by reachability: can a ret
    be reached while avoiding `block`?)"""
    seen, stack = set(), [fn.order[0]]
    while stack:
        b = stack.pop()
        if b == block:
            continue
        if b in seen:
            continue
        seen.add(b)
        if (fn.blocks[b]["term"] or "").startswith("ret "):
            return False  # a ret without passing the block
        s = _succs(fn.blocks[b]["term"])
        if s is None:
            return False
        for _, _, nb in s:
            if nb in fn.blocks:
                stack.append(nb)
    return True


def _e0005(d, ir, rules):
    """`stack pointer escapes via store into X`: the two shapes where
    the escape is a hand-off borrIR cannot model. (1) The intrusive
    list backlink: list_add(new, &local_head) writes the STACK head's
    address into the heap node's prev/next -- the node carries &head
    until the next list operation, which is the list discipline's own
    invariant (the node leaves the list before either dies). Keyed on
    the __list_add_valid_or_report(new, prev, next) debug call, whose
    arguments identify the roles. (2) The container hand-off: the
    stack address is stored into an aggregate (a caller parameter or a
    local struct) that this same function then hands to a callee --
    the rpc_message/rqstp/setup-object idiom, where the callee consumes
    the aggregate synchronously and the address's lifetime is the
    call. borrIR already grants direct call arguments this treatment
    (--escape-on-call); the shape extends it to addresses riding
    inside a passed container."""
    lines = ir if isinstance(ir, list) else ir.split("\n")
    span = (d.get("span") or {}).get("text", "").strip()
    m = re.match(r"store \S+ (%[\w.]+), ptr (%[\w.]+)", span)
    try:
        fn = FnIr(lines, (d.get("function") or "").lstrip("@"))
    except (KeyError, IndexError, RecursionError):
        return None
    if not m:
        return None
    value, target = m.group(1), m.group(2)

    # (1) the list backlink
    for li, l, b in fn.ins():
        vm = re.search(r"\s*(?:%\S+ = )?call [^@]*@__list_add_valid_or_report\(", l)
        if not vm:
            continue
        args, _ = split_args(l, l.index("(", l.index("@")) + 1)
        regs = [re.search(r"(%[\w.]+)\s*$", a.strip()).group(1)
                if re.search(r"(%[\w.]+)\s*$", a.strip()) else None for a in args]
        if len(regs) < 3 or value not in regs[1:3]:
            continue
        # the store target must select into the added node itself
        # (new->prev = prev / new->next = next), through bitcasts
        r = target
        for _ in range(4):
            d0 = (fn.defn(r) or "").split(", !dbg")[0]
            m = re.match(rf"\s*{re.escape(r)} = bitcast ptr (%[\w.]+) to ptr\b", d0)
            if m:
                r = m.group(1)
                continue
            m = re.match(rf"\s*{re.escape(r)} = getelementptr [^,]+, ptr (%[\w.]+), ", d0)
            if m and m.group(1) == regs[0]:
                return ("intrusive-list backlink: the stack list head stored "
                        "into the added node (list_add's own prev/next write)")
            break

    # (2) the container hand-off: the store target selects into an
    # aggregate -- a caller parameter, a stack local, or a heap object
    # -- that this same function then hands to a callee. borrIR already
    # grants direct call arguments this treatment (--escape-on-call:
    # `f(&stack_thing)` is never flagged); the shape extends it to
    # addresses riding inside a passed container.
    chain = _chain(fn, target)
    if chain is None:
        return None
    troot, tpath = chain
    store_line = next((li for li, l, b in fn.ins()
                       if l.strip() == span or l.strip().startswith(span)), None)
    if store_line is None:
        return None
    for li, l, b in fn.ins():
        if li <= store_line or not re.match(r"\s*(?:%\S+ = )?call ", l):
            continue
        cm = re.search(r"@([\w.]+)\(", l)
        if not cm:
            continue
        args, _ = split_args(l, l.index("(", l.index("@")) + 1)
        if args is None:
            continue
        for a in args:
            am = re.search(r"(%[\w.]+)\s*$", a.strip())
            if not am:
                continue
            arg = am.group(1)
            if arg == troot:
                return ("stack address riding into a callee through a "
                        "container aggregate (the setup-object idiom)")
            ac = _chain(fn, arg)
            if ac and ac[0] == troot and _path_prefix(ac[1], tpath):
                return ("stack address riding into a callee through a "
                        "container aggregate (the setup-object idiom)")
    return None


def _chain(fn, reg):
    """(root, path) for a register: the first non-selecting register a
    gep/bitcast chain starts from, and the constant index path (None
    when a variable index appears). The root may be a parameter, an
    alloca, or any other register (a call result: a heap object)."""
    path = []
    for _ in range(8):
        d = (fn.defn(reg) or "").split(", !dbg")[0]
        m = re.match(rf"\s*{re.escape(reg)} = bitcast ptr (%[\w.]+) to ptr\b", d)
        if m:
            reg = m.group(1)
            continue
        m = re.match(rf"\s*{re.escape(reg)} = getelementptr [^,]+, ptr (%[\w.]+), (.+?)\s*$", d)
        if m:
            idx = [x.strip() for x in m.group(2).split(",")]
            if not all(re.match(r"i\d+ -?\d+$", x) for x in idx):
                path = None
            elif path is not None:
                path = idx + path
            reg = m.group(1)
            continue
        return (reg, tuple(path) if path is not None else None)
    return None


def _path_prefix(sub, sup):
    """sub is a prefix of sup (either may be None: unknown)."""
    if sub is None or sup is None:
        return True
    return list(sup)[:len(sub)] == list(sub)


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
    # not borrow the argument, stores into non-stack places, frees-rule
    # calls that take the dedicated slot (destroy(&w): the callee frees
    # what the slot holds), atomic exchanges into non-stack places, and
    # same-module aggregate consumers (rsi_free(&rsikey): the callee
    # loads the slot's field and frees it, possibly through another
    # same-module hop -- rsc_free -> free_svc_cred)
    consumes = set()
    for li, l, b in fn.ins():
        if li == alloc_line:
            continue
        if re.match(r"\s*(?:%\S+ = )?(?:tail |musttail |notail )?call ", l):
            callee = re.search(r"@(\w+)\(", l)
            if not callee:
                # inline asm: an xchg swaps the chain value into memory
                # (the xchg(&c->identifier, p) idiom, emitted as asm at
                # -O0) -- a hand-off, the same as a store
                if re.search(r'asm sideeffect "xchg', l):
                    regs = set(re.findall(r"%[\w.]+", l))
                    if any(r in chain for r in regs) \
                            and any(r not in chain and fn.place(r) is None
                                    for r in regs):
                        consumes.add(li)
                continue
            rule = next(
                (r for r in rules if r["re"].match(callee.group(1))), None)
            args, _ = split_args(l, callee.end())
            for i, a in enumerate(args):
                am = re.search(r"(%[\w.]+)\s*$", a.strip())
                place = am and fn.place(am.group(1))
                if place in slot_places and rule and rule.get("frees") == i:
                    consumes.add(li)  # frees the pointee: destroy(&w)
                elif place and place[0] == "stable" and rule is None \
                        and _module_releases(lines, callee.group(1),
                                             fn, place, i, slot_places,
                                             rules):
                    # the aggregate holding the allocation is handed to
                    # a same-module static that frees the field
                    consumes.add(li)
                elif not hits(a):
                    continue
                elif rule and rule.get("frees") == i:
                    consumes.add(li)  # definite free
                elif rule and (rule.get("borrows") == "all"
                               or i in rule.get("borrows", [])):
                    pass  # callee only reads it
                else:
                    consumes.add(li)  # escape: the callee may keep or free it
        elif re.match(r"\s*%[\w.]+ = atomicrmw xchg ptr ", l):
            # an atomic exchange installs the chain value into a
            # non-stack place: a hand-off, the same as a store
            am = re.match(r"\s*%[\w.]+ = atomicrmw xchg ptr (%[\w.]+), ptr (%[\w.]+)", l)
            if am and am.group(2) in chain \
                    and fn.place(am.group(1)) is None:
                consumes.add(li)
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
    # null guards and IS_ERR error-range guards: branches testing the
    # chain against null, however deep the lifting chain hides it, and
    # branches testing it against the kernel error-pointer range
    # (`if (IS_ERR(task)) return PTR_ERR(task)` -- on the error edge
    # the alloc-rule callee returned an ERR_PTR, so nothing was
    # allocated; a pure allocator cannot reach that range at all)
    guard_cond, err_cond = {}, {}
    for b in fn.order:
        bm = re.match(r"br i1 (%[\w.]+),", fn.blocks[b]["term"] or "")
        if not bm:
            continue
        g = fn.null_guard(bm.group(1), hits)
        if g:
            guard_cond[bm.group(1)] = g
        e = fn.err_guard(bm.group(1), hits)
        if e is not None:
            err_cond[bm.group(1)] = e

    # equality facts are only carried for comparisons the function
    # tests at two or more branches, and root facts only for roots that
    # appear at two or more branch sites: a condition tested once can
    # never contradict itself (SSA), so carrying its fact is pure state
    # bloat -- and with a branch fact per condition the DFS state cap
    # is blown by any function with a few dozen branches (the re-tested
    # `ret == -EAGAIN` of cache_do_upcall is the shape this exists for)
    fact_counts, root_counts = {}, {}
    for b in fn.order:
        bm = re.match(r"br i1 (%[\w.]+),", fn.blocks[b]["term"] or "")
        if not bm:
            continue
        fk = fn.fact_key(bm.group(1))
        if fk:
            fact_counts[fk[0]] = fact_counts.get(fk[0], 0) + 1
        rt = fn.root(bm.group(1))
        if rt:
            root_counts[rt] = root_counts.get(rt, 0) + 1
    retest_keys = {k for k, n in fact_counts.items() if n >= 2}
    retest_roots = {k for k, n in root_counts.items() if n >= 2}
    # phis whose value a branch condition compares, with a constant
    # incoming on some edge: entering the phi's block on that edge, the
    # phi's value is known, which decides the comparison outright (the
    # `ret = -EAGAIN` store in cache_do_upcall's else-arm feeding the
    # phi that `ret != -EAGAIN` then tests -- the taken edge is
    # infeasible and no re-test ever occurs)
    compared_phis = set()
    for b in fn.order:
        bm = re.match(r"br i1 (%[\w.]+),", fn.blocks[b]["term"] or "")
        if not bm:
            continue
        fk = fn.fact_key(bm.group(1))
        if fk:
            for side in (fk[0][0], fk[0][1]):
                if side.startswith("%") \
                        and re.match(r"\s*" + re.escape(side) + r" = phi \w+ ",
                                     fn.defn(side) or ""):
                    compared_phis.add(side)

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
            # entering this block from `prev`, a phi here with a
            # constant incoming for that edge has that value on this
            # path (SSA: it is not redefined). prev joins the seen key
            # because the value now depends on the entry edge
            if use_facts and b in fn.blocks:
                for li, l in fn.blocks[b]["ins"]:
                    pm = re.match(r"\s*(%[\w.]+) = phi \w+ (.*)$",
                                   l.split(", !dbg")[0])
                    if not pm or pm.group(1) not in compared_phis:
                        continue
                    for v, p in re.findall(r"\[ ([^,]+), %(\w+) \]", pm.group(2)):
                        if p == prev and re.match(r"-?\d+$|null$", v.strip()):
                            facts = dict(facts)
                            facts[(pm.group(1), "value")] = v.strip()
            key = (b, cons, null, passed, prev,
                   tuple(sorted(facts.items(), key=lambda kv: repr(kv[0])))
                   if use_facts else ())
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
                fk = cond and fn.fact_key(cond)
                if use_facts and fk:
                    k, positive = fk
                    truth = outcome if positive else not outcome
                    # a known phi value decides the comparison outright
                    decided = False
                    for side, const in ((k[0], k[1]), (k[1], k[0])):
                        if (side, "value") in facts \
                                and re.match(r"-?\d+$|null$", const):
                            if (facts[(side, "value")] == const) != truth:
                                decided = True  # edge contradicts the value
                            break
                    if decided:
                        continue
                    if k[0] in retest_keys:
                        # a re-tested equality, unified with its own
                        # negation under different SSA names
                        # (cache_do_upcall's `ret != -EAGAIN` then
                        # `ret == -EAGAIN`)
                        if k in facts and facts[k] != truth:
                            continue  # contradicts a comparison already taken
                        nf = dict(facts)
                        nf[k] = truth
                    else:
                        nf = facts
                else:
                    root = cond and fn.root(cond) or cond
                    if use_facts and root and root in retest_roots:
                        if root in facts and facts[root] != outcome:
                            continue  # contradicts a branch already taken
                        nf = dict(facts)
                        nf[root] = outcome
                    else:
                        # not re-tested: a fact for it can never be
                        # contradicted, so carrying it is pure state
                        nf = facts
                nulled = null or (cond is not None and (
                    (guard_cond.get(cond) == "eq" and outcome)
                    or (guard_cond.get(cond) == "ne" and not outcome)
                    or (err_cond.get(cond) is True and outcome)
                    or (err_cond.get(cond) is False and not outcome)))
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
            if err_cond and not guard_cond:
                return ("only reachable with the value an ERR_PTR "
                        "(the IS_ERR error-range guard)")
            return "only reachable with the value NULL (OOM/null guard)"
        if all(h for _, _, h in ret_states):
            return "allocation is returned to the caller on every live path"
        return ("freed, escaped, returned or NULL on every path from the "
                "allocation (correlated guard, hand-off or consuming callee)")
    return None
