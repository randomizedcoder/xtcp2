# Kernel: ILA_CMD_ADD requires no attribute, so an empty add stores a zero mapping (IL4)

**Status:** question drafted ([q2](kernel-postings/q2-ila-empty-add/), 2026-12-15), held — not submitted to netdev.

**Found:** 2026-12-09, in workbench breadth wave W4 (the `ilaobj` capture family). The id is IL4 in
`iproute2-ila-seg6-ioam6.md`.

**Code checked:** linux v7.4-rc4. **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

`ILA_CMD_ADD` with no attributes at all succeeds. The kernel stores a mapping with locator match 0, locator 0,
no device, csum-mode no-action and ident-type use-format. ip reaches this whenever its own argument parsing
fails (IL3 in `iproute2-ila-seg6-ioam6.md`: ip prints the error and sends an empty request), so a typo in an
`ip ila add` command silently installs a mapping of `0:0:0:0`.

## Code (v7.4-rc4)

- `parse_nl_config` (net/ipv6/ila/ila_xlat.c:95-118) reads ILA_ATTR_LOCATOR and ILA_ATTR_LOCATOR_MATCH only
  `if (info->attrs[...])`, and defaults everything else. It never returns an error.
- `ila_xlat_nl_cmd_add_mapping` (ila_xlat.c:345-356) passes the result straight to `ila_add_mapping`.
- Neither the policy nor the op marks LOCATOR or LOCATOR_MATCH as required. `GENL_REQ_ATTR_CHECK` exists for
  exactly this, and the add should refuse with an extack naming the missing attribute.

## Trigger

In a fresh network namespace with the ila module loaded:

```
ip ila add loc_match 2001:db8:1:9          # ip: "ila: missing locator", rc 0
ip ila list                                # 0:0:0:0  0:0:0:0  *  no-actionuse-format
ip ila add loc_match X loc Y csum-mode frob   # "Bad csum-mode: frob", rc 0, same zero mapping
```

## Pinning rows

- `ilaobj/err-no-loc`, `ilaobj/err-no-loc-match`, `ilaobj/err-csum-mode`, `ilaobj/err-ident`: rc 0, and the
  list readback shows the zero mapping.

## goip

goip reproduces ip's request, empty attributes included, for parity. The kernel stores whatever arrives.
