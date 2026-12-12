# FL17: `get ... flower` sends a TCA_OPTIONS nest the kernel never reads

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL17.

## The bug

With no keys after `flower`, `flower_parse_opt()` jumps to `parse_done`, which
appends TCA_FLOWER_FLAGS 0 and, unless the protocol is `all`,
TCA_FLOWER_KEY_ETH_TYPE inside TCA_OPTIONS. On a get, the kernel's
`tc_get_tfilter()` does not parse TCA_OPTIONS.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] By inspection of `flower_parse_opt()` (the `argc == 0` jump and
      `parse_done`) and of `tc_filter_get()`, which calls `parse_fopt` for
      every get. The request bytes were not captured here.
- [x] A plain `get ... flower` works on stock (rc 0), so the extra bytes are
      harmless.

## No patch

No visible effect, so nothing to fix on its own. Avoiding the bytes would
mean `tc_filter_get()` not calling `parse_fopt` (it is called to parse the
handle, which every kind does there) or each kind learning that it is in a
get: a larger change than the problem. If FL21 is ever decided as "a get
takes no kind options", the handle parsing could move out of `parse_fopt`
and this would go away with it.

## Assessment

- Size: needs discussion (only together with FL21).
- Repro: inspection only.
- Output change: none.
- Related: FL21.

Unsent.
