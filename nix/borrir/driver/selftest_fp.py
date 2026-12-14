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
