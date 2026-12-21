# Kernel 4 rework (2026-12-16): shared key helper tried, not adopted

**Not sent. Nothing here was mailed or pushed anywhere.**

Plan item 1: replace the parse-only fix in [../old-v1](../old-v1) with one helper that builds the FDB key for both the
lookup and the insert. The helper works, but it is larger than the fix it would replace and changes the same things,
so the rework stopped here (the plan's stop rule). The demo, the before/after runs and the review findings are kept.

## What was run

[demo.sh](demo.sh) is a table: 5 rows for an entry added with a source VNI that is not the device VNI, 5 control rows
that must pass on every kernel, and a flush check that is printed, not judged.

| Kernel | Rows passing | Log |
|---|---|---|
| `1f763fa808e9~1` (6.15-rc2, before the rhashtable conversion) | 10 of 10 | [log](demo-before-1f763fa808e9.txt) |
| `1f763fa808e9` (the conversion) | 5 of 10 | [log](demo-at-1f763fa808e9.txt) |
| net `57f37cc793dc` (stock) | 5 of 10 | [log](demo-stock.txt) |
| net + parse-only fix (+5/-2, the draft) | 10 of 10 | [log](demo-parse-fix.txt) |
| net + key helper (+20/-13, [diff](helper-wip.diff)) | 10 of 10 | [log](demo-helper.txt) |

So "it worked before `1f763fa808e9`" is now run, not read. The five control rows pass everywhere.

Existing tests on stock and on the helper kernel ([stock](selftests-stock.txt), [patched](selftests-patched.txt)): the
only difference is the new test. `fib_nexthops.sh` FDB cases pass 50 of 50 on both. Limits of the test VM: no
`netstat --groups` (3 changelink rows fail on both), no bridge VLAN filtering in the config (`fdb_flush.sh` fails on
both), no mausezahn (`test_vxlan_nh.sh` skipped). These need a fuller VM before anything is sent.

The test itself fits an existing file: [selftest-in-existing-file.diff](selftest-in-existing-file.diff) adds one
31-line function to `test_vxlan_fdb_changelink.sh`. It fails on stock and passes with either fix. This replaces the
draft's new test file whichever fix is used.

## Independent review of the helper (a reviewer given the patch and the tree, not our conclusion)

| Finding | Answer |
|---|---|
| No key mismatch found; learning, changelink, vnifilter, MDB and nexthop paths are fine | Accepted |
| Neither fix restores the old behaviour exactly. Before the conversion the entry kept the foreign VNI: `flush src_vni 300` removed it. With either fix only `flush src_vni <device VNI>` does | True; seen in the logs. Must be said in the message |
| mlxsw refuses an FDB entry whose VNI is not the device VNI ("Non-default VNI is not supported"). With either fix the entry carries the device VNI, so such an add would now be offloaded | Not tested (no hardware). Must be said in the message and asked |
| A zero-MAC entry added with a foreign source VNI now counts as the default entry | Must be said in the message |
| The helper does not apply before v7.4-rc1 (it needs the `cfg` argument); the conversion is in v6.16 | A reason to prefer the parse-only fix |
| Low impact: needs CAP_NET_ADMIN and a source VNI different from the device VNI on a non-external device. iproute2 documents `src_vni` as used only in external mode. FRR sends the VNI of the device | Accepted. The mail must say this first |
| lore could not be read (HTTP 403) | Open: the duplicate search is not done |

## Result

- Keep the parse-only fix (+5/-2) as the candidate. The helper is +20/-13, changes the same behaviour and is harder
  to backport. It can be offered as a follow-up if a maintainer asks for it.
- Use the test function in the existing file instead of a new file.
- The message has to list the three behaviour differences above and ask whether `src_vni` on such a device was meant
  to be ignored or refused. Those rewrites are not done yet.
