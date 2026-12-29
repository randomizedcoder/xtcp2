# Kernel posting 8: netdevsim `devlink.sh` passes ' -1' as an unsigned size

**Not sent. Draft of 2026-12-29, `[PATCH net-next]` on `52ea7895c537`.** net-next is closed until 2027-01-04; sending
needs Dave's word after that. [send.sh](send.sh) is a dry run only.

`resource_test` puts a resource back to its maximum with `size ' -1'`. `size` is an unsigned 64-bit number; this works
only because devlink reads it with `strtoull()`, which negates it. The
[patch](0001-selftests-netdevsim-write-the-maximum-resource-size-.patch) writes 18446744073709551615 (+1/-1). The kernel
gets the same value.

It comes before [posting 24](../../next-postings/24-lib-unsigned-minus-sign/), which refuses a minus sign in the unsigned
parsers. The order is: this one, wait until it is in net-next, then posting 24. If posting 24 is not wanted, this one is
only a small cleanup.

## Tests

`nix run .#microvm-x86_64-devlink-size-patch-check` runs `resource_test` itself on netdevsim (kernel 7.3.1, selftests
from the same source, iproute2 v7.4.0). Logs: [verify/2026-12-29/](verify/2026-12-29/).

| Selftest | Stock devlink | devlink with posting 24 |
|---|---|---|
| current | pass | **fail**: "Failed to reset IPv4/fib resource size" |
| with this patch | pass | pass |

Five more rows: `size ' -1'` parses on stock and is refused with posting 24; `size -1` without the space is taken as an
option; the number parses on both. checkpatch 0/0/0, `git am` clean.

## Critical review (2026-12-29)

1. **Accepted?** Not sure. The line works today, and the author (`462ef9752686`, Jakub Kicinski, 2019) chose it. The notes
   say why and offer to drop it.
2. **Tree and tag.** net-next, no `Fixes:`, no stable.
3. **What else changes?** Nothing; the same 64-bit value is sent.
4. **One thing?** One line.
5. **Code matches message?** Yes; the sentence on getopt is row `p_bare_stock`.
6. **Test fails for the right reason?** Yes, on the line in question; the other checks in `resource_test` pass.
7. **Could the run show a problem?** The kernel path is run, not only the parser.
8. **Not covered:** the other tests in `devlink.sh` were not run. One other selftest value (`pedit ... sport set -200`)
   was not fully traced.
9. **Still current?** `52ea7895c537`. Lore not searched (it refuses automated requests); recipients from `MAINTAINERS`.
