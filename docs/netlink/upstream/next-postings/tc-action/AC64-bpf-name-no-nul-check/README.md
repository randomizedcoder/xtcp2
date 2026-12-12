# AC64: bpf NAME is printed with `rta_getattr_str` and no NUL check

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC64.

## The bug

m_bpf.c:175 and f_bpf.c:212 print NAME as a C string. A NAME with no NUL runs into what follows.
Crafted (action and filter): `prog.o:x` then several hundred `A`s from the previous record. The
kernel sends NAME NUL-terminated (`nla_put_string`).

## No patch

The two sites are easy to guard, but `rta_getattr_str()` is used the same way about 40 times in tc,
ip, bridge and devlink, and a patch for two of them invites the question. Direction: a checked
helper in libnetlink (e.g. one that returns NULL or "" unless the payload ends in NUL), then convert
callers; start with whatever AC10 does for the action kind.

## Status (2026-11-27, origin/main 35033e47)

- [x] Crafted records via `tc monitor file`, stock plain and ASan: over-long name printed, rc 0, no ASan
      report (stack buffer in `rtnl_from_file`).
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: crafted message
- Output change: none
- Related: AC10 (kind not terminated, other half of the write-up), AC63.

Unsent.
