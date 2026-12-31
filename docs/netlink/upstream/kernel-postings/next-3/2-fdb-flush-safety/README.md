# 2: keep FDB flushes from widening (B115-B117/K60)

**2026-12-29: superseded, nothing here is sent.** B115 landed as posting 22. B116 is covered by Stephen
Hemminger's `eef522c8` ("bridge: fdb: validate VLAN ID arguments", iproute2-next), which checks the flush VLAN with
`get_vlan_id()`. B117 still happens on main and next, but Stephen posted the same change on 2026-08-07 ("cleanup help and
exit codes" 5/7, not applied), so it is dropped; the same `help` skip in `bridge/vlan.c` is
[posting 32](../../../next-postings/32-bridge-fdb-flush-help/). The files below are kept as they were.

**2026-12-08: do not send as a series.** B115 moved to [posting 22](../../../next-postings/22-bridge-fdb-flush-ifindex/); B116 and B117 are held. The
`Fixes:` tags of 1/3 and 3/3 here are wrong (posting 22 has the right ones).

**Status (2026-12-08):** the three iproute2 patches are built and locally validated but unsent. K60 is closed as
intentional/documented behavior; its kernel draft must not be sent.

Source reports: [iproute2 bridge writes](../../../iproute2-bridge-write.md) B115-B117 and
[kernel FDB bulk flush](../../../kernel-fdb-bulk-flush-deletes-local.md) K60.

The initial plan treated this as one user-visible hazard with two owners. History review separated the outcome:
B115-B117 are real iproute2 selector-loss bugs, while K60's unfiltered kernel behavior is the designed ABI.

## A. iproute2: preserve the requested selectors

Completed short series, based on iproute2 `d7e038f99479`:

1. **B115:** store `ll_name_to_index()` in a type wide enough for an interface index. Verify that a bridge-port
   ifindex of 32768 and above is encoded as `NDA_IFINDEX` rather than becoming negative or a different device.
2. **B116:** parse a VLAN into a wide temporary, reject syntax and values outside the kernel's valid VLAN range,
   then encode it as `NDA_VLAN`. Negative and wrapped inputs must fail without sending a flush.
3. **B117:** make `help` stop the destructive command. It must not consume the following selector and continue.

Prefer existing parsing helpers over `atoi()`. Test the exact lower/upper VLAN boundaries, junk, negative values,
large values, and duplicate selectors. Capture the outgoing netlink request for the large-ifindex case, and use
an isolated namespace with disposable entries for end-to-end flush tests. Confirm that every rejected command
returns nonzero and leaves all entries intact.

The resulting patches, repeatable `verify.sh`, exact results and unsent cover letter are under `iproute2/`.
The build, strict checkpatch pass and stock-versus-patched namespace matrix all pass as recorded there.

## B. kernel: no change after the semantics review

K60 is not a kernel bug. Commits `1f78ee14eeac` and `564445fb4f0f` deliberately established fine-grained bulk
flushes where an empty filter matches all entries, including permanent/local entries. Current `bridge(8)`
documents the permanent selector and describes local entries as permanent. The older dynamic-only paths are
different operations, not the default for this bulk ABI.

The source-only unmasked-flags comparison can remain a hardening lead if a reachable caller is found. It does not
justify changing filterless semantics. `kernel/email-draft.txt` is marked do-not-send.

## Posting order and gates

1. The iproute2 series has passed its local gates and is ready for user review before any send.
2. Do not send the K60 kernel draft.
3. Do not claim the iproute2 fixes change the kernel's documented filterless semantics.

Patch and mail staging is under `iproute2/` and `kernel/` below.
