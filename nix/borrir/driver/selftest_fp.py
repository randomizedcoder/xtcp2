"""Post-filter selftest, two parts:

1. The fixture file: fp_cases.c through check.py --files must produce the
   classifications in fp_expected.json ("fp" = every finding of the
   function classified, "keep" = in review.txt, "none" = no finding).

2. Synthetic diagnostics over hand-written IR, for the shapes borrIR's
   own modeling does not reproduce in a small file (byval copies,
   aggregate-field borrows, the memcpy carve-out, OOM guards,
   unreachable leak returns).

usage: selftest_fp.py EXPECTED_JSON OUTDIR RULES_JSON

Adapted from the frr harness: their registration-sink and
typesafe-iterator shapes were dropped with the tables that classified
them (this postfilter keeps no name lists), and the rules file is a
parameter because iproute2 and the kernel each have their own.
"""

import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ownership  # noqa: E402
import postfilter  # noqa: E402

bad = 0


def check(desc, ok):
    global bad
    bad += not ok
    print(f"{'PASS' if ok else 'FAIL'}  {desc}")


def diag(code, message, function, line, text, acquired=None, secs=()):
    d = {"code": code, "message": message, "function": function,
         "span": {"line": line, "text": text}, "secondary": []}
    if acquired:
        d["secondary"].append({"message": f"`{acquired[0]}` (owned heap allocation) acquired here",
                               "span": {"line": acquired[1], "text": acquired[2]}})
    for m, t in secs:
        d["secondary"].append({"message": m, "span": {"line": 1, "text": t}})
    return d


def ir_find(ir, needle):
    return next(i + 1 for i, l in enumerate(ir) if needle in l)


def one(desc, d, ir, rules, want):
    got = postfilter.classify(d, ir, rules)
    ok = (got is None and want is None) or (want and got and want in got)
    check(f"{desc}: {got!r}", ok)


def synthetic(rules):
    # byval struct copy
    one("byval copy",
        diag("E0004", "cannot mutate through immutable borrow `%1`", "mac_add", 3,
             "  call void @mac_add_l2vni(ptr %0, ptr byval(%struct.ipaddr) align 8 %1)"),
        ["define void @mac_add(ptr %0) {"], rules, "byval struct copy")

    # aggregate-field borrow (the parent + embedded-field shape)
    one("aggregate-field borrow",
        diag("E0003", "cannot borrow `%12` as mutable because it is already borrowed as immutable",
             "conf_copy", 5, "  %17 = getelementptr inbounds nuw %struct.peer, ptr %12, i32 0, i32 0",
             secs=[("prior borrow `%14` created here",
                    "  %14 = getelementptr inbounds nuw [10 x %struct.bgp_filter], ptr %12, i64 0, i64 %13")]),
        ["define void @conf_copy(ptr %12) {"], rules, "aggregate-field borrow")

    # memcpy with a GEP secondary stays in review
    one("memcpy overlap stays in review",
        diag("E0003", "mutable aliasing violation in call to `@llvm.memcpy.p0.p0.i64`",
             "frame", 4, "  call void @llvm.memcpy.p0.p0.i64(ptr %1, ptr %2, i64 16, i1 false)",
             secs=[("prior borrow `%3` created here",
                    "  %3 = getelementptr inbounds nuw %struct.buf, ptr %0, i32 0, i32 2")]),
        ["define void @frame(ptr %0) {"], rules, None)

    # memmove is defined overlap
    one("memmove",
        diag("E0006", "cannot mutate `%0` while `%0` is borrowed by `%3`", "compact", 2,
             "  call void @llvm.memmove.p0.p0.i64(ptr %0, ptr %1, i64 8, i1 false)"),
        ["define void @compact(ptr %0, ptr %1) {"], rules, "memmove")

    # W0001: informational provenance notes
    one("W0001 inttoptr",
        diag("W0001", "pointer provenance lost via `inttoptr`", "lh_entry_k", 2,
             "  %2 = inttoptr i64 %0 to ptr"),
        ["define ptr @lh_entry_k(i64 %0) {"], rules, "inttoptr provenance")

    # E0007: OOM guard -- the flagged return is only reachable when the
    # value is NULL
    ir = ["define i32 @oom() {",
          "entry:",
          "  %j = call ptr @json_object_new_object()",
          "  %c = icmp eq ptr %j, null",
          "  br i1 %c, label %oom, label %ok",
          "oom:",
          "  ret i32 1",
          "ok:",
          "  ret i32 0",
          "}"]
    one("null/OOM guard",
        diag("E0007", "owned allocation `%j` leaks at function return", "oom",
             ir_find(ir, "ret i32 1"), "  ret i32 1",
             acquired=("%j", ir_find(ir, "json_object_new_object"),
                       "  %j = call ptr @json_object_new_object()")),
        ir, rules, "NULL")

    # E0007: leak return not reachable from the allocation (goto out past it)
    ir = ["define i32 @unreach(i1 %bad) {",
          "entry:",
          "  br i1 %bad, label %out, label %alloc",
          "out:",
          "  ret i32 1",
          "alloc:",
          "  %j = call ptr @json_object_new_object()",
          "  ret i32 0",
          "}"]
    one("unreachable from the allocation",
        diag("E0007", "owned allocation `%j` leaks at function return", "unreach",
             ir_find(ir, "ret i32 1"), "  ret i32 1",
             acquired=("%j", ir_find(ir, "json_object_new_object"),
                       "  %j = call ptr @json_object_new_object()")),
        ir, rules, "not reachable")

    # E0007: correlated guard -- free under the same condition as the alloc
    ir = ["define i32 @corr(i1 %uj, ptr %vty) {",
          "entry:",
          "  br i1 %uj, label %alloc, label %text",
          "alloc:",
          "  %j = call ptr @json_object_new_object()",
          "  br label %join",
          "text:",
          "  br label %join",
          "join:",
          "  %.0 = phi ptr [ %j, %alloc ], [ null, %text ]",
          "  br i1 %uj, label %free, label %end",
          "free:",
          "  %r = call i32 @vty_json(ptr %vty, ptr %.0)",
          "  br label %end",
          "end:",
          "  ret i32 0",
          "}"]
    one("correlated guard",
        diag("E0007", "owned allocation `%j` leaks at function return", "corr",
             ir_find(ir, "ret i32 0"), "  ret i32 0",
             acquired=("%j", ir_find(ir, "json_object_new_object"),
                       "  %j = call ptr @json_object_new_object()")),
        ir, rules, "every path")

    # E0007: a clean leak path stays in review
    ir = ["define i32 @leak(i1 %e, ptr %vty) {",
          "entry:",
          "  %j = call ptr @json_object_new_object()",
          "  br i1 %e, label %early, label %ok",
          "early:",
          "  ret i32 1",
          "ok:",
          "  %r = call i32 @vty_json(ptr %vty, ptr %j)",
          "  ret i32 %r",
          "}"]
    one("real leak path stays in review",
        diag("E0007", "owned allocation `%j` leaks at function return", "leak",
             ir_find(ir, "ret i32 1"), "  ret i32 1",
             acquired=("%j", ir_find(ir, "json_object_new_object"),
                       "  %j = call ptr @json_object_new_object()")),
        ir, rules, None)

    # ---- the NFS adjudication round's shapes (analysis-status.md N3) ----
    # a frees-rule callee that exists in whichever corpus is running
    frees0 = next(r["match"].split("|")[0]
                  for r in rules if r.get("frees") == 0 and not r.get("borrows"))

    # E0007: IS_ERR error-range guard -- on the error edge the
    # alloc-rule callee returned an ERR_PTR, nothing was allocated
    ir = ["define i32 @iserr() {",
          "entry:",
          f"  %t = call ptr @new_thing()",
          "  %p = ptrtoint ptr %t to i64",
          "  %c = icmp uge i64 %p, -4095",
          "  br i1 %c, label %err, label %ok",
          "err:",
          "  ret i32 -5",
          "ok:",
          f"  call void @{frees0}(ptr %t)",
          "  ret i32 0",
          "}"]
    one("IS_ERR guard",
        diag("E0007", "owned allocation `%t` leaks at function return", "iserr",
             ir_find(ir, "ret i32 -5"), "  ret i32 -5",
             acquired=("%t", ir_find(ir, "new_thing"),
                       "  %t = call ptr @new_thing()")),
        ir, rules, "ERR_PTR")

    # E0007: ZERO_OR_NULL_PTR -- the zero-size sentinel band is not
    # an allocation either
    ir = ["define i32 @zeroor() {",
          "entry:",
          "  %t = call ptr @new_thing()",
          "  %p = ptrtoint ptr %t to i64",
          "  %c = icmp ule i64 %p, ptrtoint (ptr inttoptr (i64 16 to ptr) to i64)",
          "  br i1 %c, label %err, label %ok",
          "err:",
          "  ret i32 -12",
          "ok:",
          f"  call void @{frees0}(ptr %t)",
          "  ret i32 0",
          "}"]
    one("ZERO_OR_NULL_PTR guard",
        diag("E0007", "owned allocation `%t` leaks at function return", "zeroor",
             ir_find(ir, "ret i32 -12"), "  ret i32 -12",
             acquired=("%t", ir_find(ir, "new_thing"),
                       "  %t = call ptr @new_thing()")),
        ir, rules, "ERR_PTR")

    # E0007: a phi's constant incoming decides the comparison -- the
    # else-arm stored -11, the merge's phi yields it on that edge, and
    # the branch testing it cannot take the other side
    ir = ["define i32 @phifact(i1 %e) {",
          "entry:",
          "  %j = call ptr @new_thing()",
          "  br i1 %e, label %err, label %ok",
          "err:",
          "  br label %m",
          "ok:",
          f"  call void @{frees0}(ptr %j)",
          "  br label %m",
          "m:",
          "  %v = phi i32 [ -11, %err ], [ 0, %ok ]",
          "  %c = icmp eq i32 %v, -11",
          "  br i1 %c, label %free, label %skip",
          "free:",
          f"  call void @{frees0}(ptr %j)",
          "  ret i32 0",
          "skip:",
          "  ret i32 0",
          "}"]
    one("phi constant incoming decides the guard",
        diag("E0007", "owned allocation `%j` leaks at function return", "phifact",
             ir_find(ir, "ret i32 0"), "  ret i32 0",
             acquired=("%j", ir_find(ir, "new_thing"),
                       "  %j = call ptr @new_thing()")),
        ir, rules, "every path")

    # E0007: a re-tested equality contradicts itself under a different
    # SSA name (`ret != -EAGAIN` then `ret == -EAGAIN`)
    ir = ["define i32 @retag(i32 %r) {",
          "entry:",
          "  %j = call ptr @new_thing()",
          "  %a = icmp ne i32 %r, -11",
          "  br i1 %a, label %skip_free, label %maybe_free",
          "skip_free:",
          "  br label %t2",
          "maybe_free:",
          f"  call void @{frees0}(ptr %j)",
          "  br label %t2",
          "t2:",
          "  %b = icmp eq i32 %r, -11",
          "  br i1 %b, label %free, label %leak",
          "free:",
          f"  call void @{frees0}(ptr %j)",
          "  ret i32 0",
          "leak:",
          "  ret i32 0",
          "}"]
    one("re-tested equality contradicts itself",
        diag("E0007", "owned allocation `%j` leaks at function return", "retag",
             ir_find(ir, "ret i32 0"), "  ret i32 0",
             acquired=("%j", ir_find(ir, "new_thing"),
                       "  %j = call ptr @new_thing()")),
        ir, rules, "every path")

    # E0007: same-module aggregate consumer -- the field's free is in
    # the callee's body, proved by walking its gep/load/frees chain
    ir = ["%struct.box = type { ptr }",
          "define i32 @container() {",
          "entry:",
          "  %box = alloca %struct.box",
          "  %p = call ptr @new_thing()",
          "  %f = getelementptr %struct.box, ptr %box, i32 0, i32 0",
          "  store ptr %p, ptr %f",
          "  call void @box_free(ptr %box)",
          "  ret i32 0",
          "}",
          "define internal void @box_free(ptr %b) {",
          "  %f = getelementptr %struct.box, ptr %b, i32 0, i32 0",
          "  %v = load ptr, ptr %f",
          f"  call void @{frees0}(ptr %v)",
          "  ret void",
          "}"]
    one("same-module aggregate consumer",
        diag("E0007", "owned allocation `%p` leaks at function return", "container",
             ir_find(ir, "ret i32 0"), "  ret i32 0",
             acquired=("%p", ir_find(ir, "new_thing"),
                       "  %p = call ptr @new_thing()")),
        ir, rules, "every path")

    # E0007: an inline-asm xchg installs the value -- a hand-off
    ir = ["@g = global ptr null",
          "define i32 @xchgasm() {",
          "entry:",
          "  %p = call ptr @new_thing()",
          '  %r = call ptr asm sideeffect "xchgq ${0:q}, $1", '
          '"=r,=*m,0,*m,~{memory}"(ptr elementtype(ptr) @g, ptr %p, '
          "ptr elementtype(ptr) @g)",
          "  ret i32 0",
          "}"]
    one("inline-asm xchg hand-off",
        diag("E0007", "owned allocation `%p` leaks at function return", "xchgasm",
             ir_find(ir, "ret i32 0"), "  ret i32 0",
             acquired=("%p", ir_find(ir, "new_thing"),
                       "  %p = call ptr @new_thing()")),
        ir, rules, "every path")

    # E0005: the intrusive-list backlink -- list_add(new, &head) stores
    # the stack head's address into the added node
    ir = ["%struct.list_head = type { ptr, ptr }",
          "define void @listadd() {",
          "entry:",
          "  %head = alloca %struct.list_head",
          "  %n = call ptr @new_thing()",
          "  call i1 @__list_add_valid_or_report(ptr %n, ptr %head, ptr %head)",
          "  %np = getelementptr %struct.list_head, ptr %n, i32 0, i32 1",
          "  store ptr %head, ptr %np",
          "  ret void",
          "}"]
    one("list_add backlink",
        diag("E0005", "stack pointer `%head` escapes current function via store into `%np`",
             "listadd", ir_find(ir, "store ptr %head"), "  store ptr %head, ptr %np"),
        ir, rules, "intrusive-list backlink")

    # E0005: the stack address rides into a callee through a local
    # container (the setup-object idiom)
    ir = ["%struct.rpcmsg = type { ptr, ptr }",
          "define void @setupcall() {",
          "entry:",
          "  %msg = alloca %struct.rpcmsg",
          "  %args = alloca i32",
          "  %f = getelementptr %struct.rpcmsg, ptr %msg, i32 0, i32 1",
          "  store ptr %args, ptr %f",
          "  call void @rpc_call(ptr %msg)",
          "  ret void",
          "}"]
    one("container hand-off (local setup object)",
        diag("E0005", "stack pointer `%args` escapes current function via store into `%f`",
             "setupcall", ir_find(ir, "store ptr %args"), "  store ptr %args, ptr %f"),
        ir, rules, "container aggregate")

    # E0005: the same, with the container being a caller parameter
    # (the out-param idiom: msg->rpc_resp = &result)
    ir = ["%struct.rpcmsg = type { ptr, ptr }",
          "define void @outparam(ptr %m) {",
          "entry:",
          "  %res = alloca i32",
          "  %f = getelementptr %struct.rpcmsg, ptr %m, i32 0, i32 1",
          "  store ptr %res, ptr %f",
          "  call void @rpc_call(ptr %m)",
          "  ret void",
          "}"]
    one("container hand-off (parameter out-param)",
        diag("E0005", "stack pointer `%res` escapes current function via store into `%f`",
             "outparam", ir_find(ir, "store ptr %res"), "  store ptr %res, ptr %f"),
        ir, rules, "container aggregate")

    # E0005: a stack address stored into a container that never
    # reaches any callee stays for review
    ir = ["%struct.rpcmsg = type { ptr, ptr }",
          "define void @nostore() {",
          "entry:",
          "  %msg = alloca %struct.rpcmsg",
          "  %args = alloca i32",
          "  %f = getelementptr %struct.rpcmsg, ptr %msg, i32 0, i32 1",
          "  store ptr %args, ptr %f",
          "  ret void",
          "}"]
    one("container never handed to a callee stays in review",
        diag("E0005", "stack pointer `%args` escapes current function via store into `%f`",
             "nostore", ir_find(ir, "store ptr %args"), "  store ptr %args, ptr %f"),
        ir, rules, None)

    # E0003: a conditional selector (phi) that reaches the other
    # argument's base on some edge -- the parent + embedded idiom
    # (rpc_new_client's timeout = args->timeout ? : &clnt->cl_timeout_default)
    ir = ["%struct.c = type { i32, %struct.t }",
          "define void @phi_parent(ptr %clnt, i1 %sel) {",
          "entry:",
          "  %inner = getelementptr %struct.c, ptr %clnt, i32 0, i32 1",
          "  br i1 %sel, label %a, label %b",
          "a:",
          "  br label %m",
          "b:",
          "  br label %m",
          "m:",
          "  %t = phi ptr [ %inner, %a ], [ %clnt, %b ]",
          "  call void @set_transport(ptr %clnt, ptr %t)",
          "  ret void",
          "}"]
    one("parent + embedded through a phi selector",
        diag("E0003", "mutable aliasing violation in call to `@set_transport`: "
             "`%clnt` and `%t` both alias `%clnt`", "phi_parent",
             ir_find(ir, "call void @set_transport"),
             "  call void @set_transport(ptr %clnt, ptr %t)"),
        ir, rules, "parent + embedded-field")

    # E0003: the same immutable global in two arguments
    ir = ["@.str = private unnamed_addr constant i32 5,",
          "define void @sametwice() {",
          "entry:",
          "  call void @fmt(ptr @.str, ptr @.str)",
          "  ret void",
          "}"]
    one("same const global passed twice",
        diag("E0003", "mutable aliasing violation in call to `@fmt`: "
             "`@.str` and `@.str` both alias `@.str`", "sametwice",
             ir_find(ir, "call void @fmt"), "  call void @fmt(ptr @.str, ptr @.str)"),
        ir, rules, "same pointer passed twice")

    # E0003: ... but a MUTABLE global in two mutable-modeled parameters
    # stays for review
    ir = ["@.mut = global ptr null",
          "define void @muttwice() {",
          "entry:",
          "  call void @fmt(ptr @.mut, ptr @.mut)",
          "  ret void",
          "}"]
    one("same mutable global passed twice stays in review",
        diag("E0003", "mutable aliasing violation in call to `@fmt`: "
             "`@.mut` and `@.mut` both alias `@.mut`", "muttwice",
             ir_find(ir, "call void @fmt"), "  call void @fmt(ptr @.mut, ptr @.mut)"),
        ir, rules, None)

    # E0003: two loads of the same stack slot are the same value
    # (setacls(inode, acl, acl))
    ir = ["define void @twice() {",
          "entry:",
          "  %slot = alloca ptr",
          "  %v1 = load ptr, ptr %slot",
          "  %v2 = load ptr, ptr %slot",
          "  call void @setacls(ptr %v1, ptr %v2)",
          "  ret void",
          "}"]
    one("two loads of one slot passed twice",
        diag("E0003", "mutable aliasing violation in call to `@setacls`: "
             "`%v1` and `%v2` both alias `%v1`", "twice",
             ir_find(ir, "call void @setacls"), "  call void @setacls(ptr %v1, ptr %v2)"),
        ir, rules, "same pointer passed twice")

    # E0006: memcpy with destination and source the same place -- the
    # compiler-emitted struct self-assignment
    ir = ["define void @selfcpy(ptr %1) {",
          "entry:",
          "  call void @llvm.memcpy.p0.p0.i64(ptr %1, ptr %1, i64 16, i1 false)",
          "  ret void",
          "}"]
    one("memcpy self-assignment",
        diag("E0006", "cannot mutate `%1` while `%1` is borrowed by `%1`", "selfcpy",
             ir_find(ir, "call void @llvm.memcpy"),
             "  call void @llvm.memcpy.p0.p0.i64(ptr %1, ptr %1, i64 16, i1 false)"),
        ir, rules, "self-assignment")

    # E0006: the compiler-generated swap's array-for-array leg, between
    # the fill and the drain through a stack temp
    ir = ["%struct.e = type { i64 }",
          "define void @swapfn(ptr %a) {",
          "entry:",
          "  %tmp = alloca %struct.e",
          "  %x = getelementptr %struct.e, ptr %a, i32 0, i32 0",
          "  %y = getelementptr %struct.e, ptr %a, i32 0, i32 1",
          "  call void @llvm.memcpy.p0.p0.i64(ptr %tmp, ptr %x, i64 8, i1 false)",
          "  call void @llvm.memcpy.p0.p0.i64(ptr %x, ptr %y, i64 8, i1 false)",
          "  call void @llvm.memcpy.p0.p0.i64(ptr %y, ptr %tmp, i64 8, i1 false)",
          "  ret void",
          "}"]
    one("compiler-generated swap group",
        diag("E0006", "cannot mutate `%x` while `%a` is borrowed by `%y`", "swapfn",
             ir_find(ir, "memcpy.p0.p0.i64(ptr %x, ptr %y"),
             "  call void @llvm.memcpy.p0.p0.i64(ptr %x, ptr %y, i64 8, i1 false)"),
        ir, rules, "swap group")

    # E0004: the function's readnone parameter forwarded on to an
    # unannotated callee (clang 22 spells readonly as readnone for
    # kmap_local_folio's folio parameter)
    one("readnone parameter forwarded",
        diag("E0004", "cannot mutate through immutable borrow `%0`", "kmap_local_folio", 3,
             "  %3 = call ptr @folio_address(ptr %0)",
             secs=[("`%0` is a shared borrow (&)",
                    "define internal ptr @kmap_local_folio(ptr noundef readnone %0, i64 %1) {")]),
        ["define internal ptr @kmap_local_folio(ptr noundef readnone %0, i64 %1) {"],
        rules, "readonly parameter forwarded")



def fixtures(expected_path, outdir):
    rows = json.load(open(expected_path))
    report = open(os.path.join(outdir, "report.txt")).read().splitlines()
    fp = {re.sub(r" \[fp: .*\]$", "", l)
          for l in open(os.path.join(outdir, "fp.txt")).read().splitlines()}
    review = set(open(os.path.join(outdir, "review.txt")).read().splitlines())
    byfn = {}
    for l in report:
        m = re.search(r"\(in (\w+)\) \[\w+\]$", l)
        if m:
            byfn.setdefault(m.group(1), []).append(l)
    for r in rows:
        lines = byfn.pop(r["function"], [])
        if r["expect"] == "none":
            check(f"{r['description']}: no findings", not lines)
        elif r["expect"] == "fp":
            check(f"{r['description']}: classified",
                  lines and all(l in fp for l in lines))
        else:
            check(f"{r['description']}: kept for review",
                  lines and all(l in review for l in lines))
    for fn in byfn:
        check(f"unexpected findings in {fn}", False)


def main():
    expected_path, outdir, rules_path = sys.argv[1:4]
    synthetic(ownership.load_rules(rules_path))
    fixtures(expected_path, outdir)
    print(f"selftest_fp: {bad} failures")
    sys.exit(bool(bad))


if __name__ == "__main__":
    main()
