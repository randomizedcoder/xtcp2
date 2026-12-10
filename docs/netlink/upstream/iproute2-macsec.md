# iproute2: `ip macsec` and the macsec link (MS)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W3 (`docs/netlink/coverage-status.md`, "Workbench breadth"),
the first workbench captures of `ip macsec`.

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipmacsec.c), linux v7.4-rc4 (drivers/net/macsec.c).
**Seen live:** workbench kernel 7.3.1, ip 7.2.0. Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/macsec/`, each on a
dummy parent with a fixed MAC (02:00:00:00:00:10), so the SCI is stable.

### MS1: RXSC_ATTR_ACTIVE is read as a u32 (lead)

- **Site:** ipmacsec.c:1051 reads `MACSEC_RXSC_ATTR_ACTIVE` with `rta_getattr_u32`. The kernel puts a u8
  (drivers/net/macsec.c, `nla_put_u8` in the RXSC dump; the policy is `NLA_POLICY_MAX(NLA_U8, 1)` at macsec.c:1686).
- **Outcome on the workbench:** `state on` prints correctly, because the attribute is padded to 4 bytes and the
  pad bytes are zero. A big-endian host, or any non-zero pad, would misread it.
- **Pinning row:** `macsec/rxsc-active` (the capture holds the 1-byte attribute). A goip unit test with a crafted
  attribute pins the width.
- **Status:** lead, confirmed in the code. It can't misprint on a little-endian workbench.

### MS2: `address` without `port` is dropped, and port 0 is sent

- **Site:** ipmacsec.c:326 (sci parsing) and :1365 (link options). `address` only feeds the SCI when `port` is
  also given; on its own it is parsed and discarded, and IFLA_MACSEC_PORT 0 is sent.
- **Trigger:** `ip link add link d0 ms0 type macsec address 02:00:00:00:00:09`.
- **Outcome:** rc 0. `ip -d link show ms0` reports `sci 0200000000100000`: the parent's MAC with port 0, not the
  given address.
- **Pinning row:** `macsec/address-noport`.
- **goip:** to match ip.
- **Status:** confirmed.

### MS3: `replay off window N` drops the window, and 2^32-1 can't be set

- **Site:** ipmacsec.c:1496-1516. `window` defaults to -1 as a "not set" sentinel. With `replay off` the window
  is accepted and never sent. `window 4294967295` equals the sentinel, so `replay on window 4294967295` is
  refused as "no window set", although the usage says `window { 0..2^32-1 }`.
- **Outcome:** `replay off window 32` exits 0 and the link shows `replay off` with no window.
  `replay on window 4294967295` prints `replay protection enabled, but no window set. did you mean 'replay on
  window VALUE'?` and exits 1.
- **Pinning rows:** `macsec/replay-off-window`, `macsec/window-max`.
- **Status:** confirmed.

### MS4: `ip -d link show` prints the window with %d

- **Site:** ipmacsec.c:1311-1312 (`"window %d "`); `ip macsec show` uses `%u` (ipmacsec.c:732).
- **Trigger:** `ip link add link d0 ms0 type macsec port 1 replay on window 2147483648`.
- **Outcome:** `ip -d link show ms0` prints `replay on window -2147483648`, and `ip macsec show` prints
  `window 2147483648`.
- **Pinning row:** `macsec/window-big`.
- **goip:** to match ip in each.
- **Status:** confirmed.

### MS5: trailing words are ignored; a short key id or salt is zero-padded

- **Site:** ipmacsec.c:509,537 (the SA and SC parsers stop without checking for leftover words) and :215 (salt
  and key id copied into fixed-size buffers, the rest left zero).
- **Trigger:** `ip macsec del ms0 tx sa 1 junk`; `... key 0102 KEY`; `... salt 8383 ssci 1`.
- **Outcome:** each is rc 0. `junk` is ignored. The key id prints as `01020000000000000000000000000000`. The
  12-byte salt is sent as `8383` followed by ten zero bytes.
- **Pinning rows:** `macsec/del-junk`, `macsec/key-id-short`, `macsec/salt-short`.
- **Status:** confirmed.

### MS6: an XPN SA prints PN and SSCI run together

- **Site:** ipmacsec.c:938-942 (tx) and :1015-1019 (rx): `" PN %llu,"` is followed by `"SSCI %08x"` with no
  separator, and then `" state %s,"`.
- **Trigger:** an XPN SA, `ip macsec add ms0 tx sa 0 xpn 1 on key 01 KEY salt SALT ssci 1`.
- **Outcome:** `0: PN 1,SSCI 00000001 state on, key ...`. The non-XPN line is `0: PN 1, state on, key ...`.
- **Pinning rows:** `macsec/salt-short`, `macsec/tx-sa-xpn`.
- **goip:** to match ip's bytes.
- **Status:** confirmed. New in W3.

### Note: `ip macsec` with no verb prints the usage

`ip macsec` exits 255 with the usage, where most objects show. ipmacsec.c `do_ipmacsec` sends `argc < 1` to
`usage()`. It is consistent with the source's intent, and recorded for goip's parity. Pinned by `macsec/bare`.

### Note: an active SA can't be deleted

`ip macsec del ms0 tx sa 1` on an active SA is EBUSY. The kernel requires the SA to be set off first. This is
by design. Pinned by `macsec/err-del-active`.
