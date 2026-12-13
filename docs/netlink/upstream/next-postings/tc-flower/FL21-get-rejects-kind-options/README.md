# FL21: `get ... flower ip_proto tcp` parses the key, then calls it garbage

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL21.

## The bug

`tc_filter_get()` passes argc/argv to `parse_fopt` by value. flower parses
valid keys from its copy; the caller's are unchanged, so `if (argc)` then
fails with `Garbage instead of arguments "ip_proto ...". Try "tc filter
help".`, rc 255. Nothing is sent. Every kind behaves this way.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`, `dev lo`, clsact):
      `get ... handle 1 flower ip_proto tcp`: the Garbage message, rc 255;
      `... flower bogus`: `What is "bogus"?`; `... flower`: prints the filter.
- [x] By inspection: the kernel's `tc_get_tfilter()` finds the filter by
      chain, prio, protocol and handle and never reads TCA_OPTIONS.

## No patch

Needs a design decision, and the obvious patch is the wrong one. Making the
check pass (e.g. clearing argc after `parse_fopt` succeeds) would let tc send
keys the kernel ignores: `get ... flower ip_proto udp` would print a tcp
filter and look like a lookup by key. Refusing is the right outcome; only
the wording is odd. Directions: (a) leave it; (b) for a get, test `argc`
BEFORE `parse_fopt` and say that a get takes no filter options, which also
stops the pointless parse and the FL17 bytes, but changes which message an
invalid option gets (rc 1 today, from the kind's parser). The usage text
already shows no options after FILTER_TYPE for get.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: an error message, if (b).
- Related: FL17, FL22 (same function, has a patch).

Unsent.
