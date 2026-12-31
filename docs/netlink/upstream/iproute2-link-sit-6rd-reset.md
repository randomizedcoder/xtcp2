# iproute2: `type sit 6rd-reset` segfaults (S6)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-10-25, by the KC5-T03 capture run (V046) ([goip-link-kinds.md](../goip-link-kinds.md)).
Recorded here, and reproduced again on 7.3.0, 2026-12-24.

**Code checked:** iproute2 v7.3.0-88-gee771593 (ip/link_iptnl.c, lib/utils.c).
**Seen live:** ip 7.3.0 in `unshare -rn`.

### S6-1: `6rd-reset` writes into a string literal

- **Site:** ip/link_iptnl.c:288, `get_prefix(&ip6rdprefix, "2002::/16", AF_INET6)`. `get_prefix_1`
  (lib/utils.c:688) splits its argument in place: it writes a NUL over the `/`, then puts it back. The literal is
  in read-only memory. No other caller in the tree passes a literal.
- **Trigger:** `ip link add st9 type sit 6rd-reset`; `ip link set st8 type sit 6rd-reset`.
- **Expected:** the 6rd prefix goes back to `2002::/16` and the relay prefix to none.
- **Outcome:** SIGSEGV (rc 139) for both, before any request is sent. The option has never worked since the
  commit below.
- **Introduced by:** `7bda9fd3` (2018-02-12). Before it the argument was `"2002::"`, with no slash to overwrite.
- **Not affected:** `ip tunnel 6rd dev X 6rd-reset` (ip/iptunnel.c `do_6rd`) doesn't call `get_prefix`.
- **goip:** refuses the word.
- **Status:** confirmed on 7.3.0; the code is unchanged at ee771593.
