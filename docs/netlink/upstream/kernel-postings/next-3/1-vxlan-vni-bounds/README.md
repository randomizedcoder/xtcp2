# 1: bound VXLAN VNI-filter endpoints (K45/K52)

**Status:** closed; fixed independently in net-next, and no local patch or mail was sent.

Source report: [kernel-vxlan-vnifilter-vni-unbounded.md](../../../kernel-vxlan-vnifilter-vni-unbounded.md).

## Upstream resolution

Net-next `fa54bbfafb9e` contains `4d00df6019f8` ("vxlan: vnifilter: reject VNIs outside the 24-bit space"). The
patch bounds both endpoints at `VXLAN_N_VID - 1` before mutation and changes the loop counter to `u32`, exactly
covering K45 and K52. Do not create or send a duplicate patch.

## Scope

Fix the common invariant behind both findings: a VNI-filter endpoint must be in the 24-bit VNI domain. K45 is
the safe live proof that an endpoint at `VXLAN_N_VID` is accepted. K52 is the source-proven consequence at
`0xffffffff`: the signed loop counter can wrap while additions and notifications continue under RTNL.

The preferred functional patch should:

- reject START and END values at or above `VXLAN_N_VID`, with an extack that names the bad endpoint;
- reject a reversed range rather than ACKing a no-op;
- make the iteration type and termination safe without relying on signed promotion; and
- preserve valid VNI 0 and the upper valid VNI, `VXLAN_N_VID - 1`.

Keep endpoint validation and loop safety in one patch if they form one small invariant. Put the regression test
in a second patch if the relevant selftest framework supports it. Do not add an arbitrary maximum range length
without measuring the remaining full-domain case and getting maintainer agreement; endpoint validation removes
the wrap, but a very large valid range may still deserve a separate resource-limit discussion.

## Safe test matrix

| Case | Stock | Patched |
|---|---|---|
| single `VXLAN_N_VID - 1` | accepted | accepted |
| single `VXLAN_N_VID` | incorrectly accepted (safe K45 proof) | rejected with extack |
| range ending at `VXLAN_N_VID` | incorrectly accepted at the boundary | rejected before mutation |
| reversed small range | ACKed no-op | rejected |
| single `0xffffffff` | **do not run** | rejected immediately, no entries and no RTNL stall |

Also test a normal small add/delete range, verify notifications and readback, and run the existing VXLAN/VNI
selftests. Check the patched kernel log for lockup, allocation and warning messages. A stock test must never send
the K52 endpoint.

## Decisions required while coding

- Whether the current policy helpers can provide the needed endpoint-specific extack, or validation belongs in
  `vxlan_process_vni_filter()` before any mutation.
- Whether the safe loop change is necessary after validation or is useful defense in depth.
- Whether the full valid 24-bit range needs a separately justified cap or chunking design.
- The correct `Fixes:` commit and stable disposition, from current history rather than the old source snapshot.

## Historical deliverables

- `patches/0001-...patch`: bounds/iteration fix.
- `patches/0002-...patch`: regression test, if the test is not naturally part of patch 1.
- `email-draft.txt`: retained as a do-not-send record of the superseded plan.
