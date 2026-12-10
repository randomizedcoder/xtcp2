# iproute2: `ip l2tp` (L2)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W4 (`docs/netlink/coverage-status.md`, "Workbench breadth"),
the first workbench captures of `ip l2tp`.

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipl2tp.c), linux v7.4-rc4 (net/l2tp/l2tp_netlink.c).
**Seen live:** workbench kernel 7.3.1, ip 7.2.0. Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/l2tp/`.

### L2-1: `show tunnel` and `show session` filters do nothing

- **Site:** ipl2tp.c:448-460 adds L2TP_ATTR_CONN_ID and L2TP_ATTR_SESSION_ID to the dump request and expects the
  kernel to filter. The kernel's dumpit (`l2tp_nl_cmd_session_dump`, `l2tp_nl_cmd_tunnel_dump`) ignores request
  attributes, and `get_response` prints every reply.
- **Trigger:** two sessions in tunnel 1, then `ip l2tp show session session_id 2 tunnel_id 1`.
- **Outcome:** both sessions print, rc 0.
- **Pinning row:** `l2tp/show-filter`.
- **goip:** to match ip.
- **Status:** confirmed.

### L2-2: a cookie carries into the next session in a dump

- **Site:** ipl2tp.c:370-375 copies L2TP_ATTR_COOKIE and L2TP_ATTR_PEER_COOKIE into `data->config` only when
  present. `data` lives across the whole dump and is not reset per message, so a session with no cookie keeps
  the previous session's `cookie_len` and bytes.
- **Trigger:** session 1 with `cookie 0102030405060708 peer_cookie 11121314`, then session 2 with no cookie,
  then `ip l2tp show session`.
- **Outcome:** session 2 prints `cookie 0102030405060708  peer cookie 11121314`; `-j` prints the same keys. The
  kernel's reply for session 2 has no cookie attributes.
- **Pinning rows:** `l2tp/cookie-carry`, `l2tp/cookie-carry-json`.
- **goip:** to match ip's bytes (parity), recorded here as the reason.
- **Status:** confirmed.

### L2-3: `del tunnel ... session_id N` deletes the session

- **Site:** ipl2tp.c:794-800 (`do_del`). `if (p.session_id) return delete_session(&p);` runs before the tunnel
  branch, whatever the first word was.
- **Trigger:** tunnel 1 with sessions 1 and 2, then `ip l2tp del tunnel tunnel_id 1 session_id 2`.
- **Outcome:** rc 0. Session 2 is deleted, and tunnel 1 and session 1 stay.
- **Pinning row:** `l2tp/del-tunnel-session`.
- **goip:** to match ip.
- **Status:** confirmed.

### L2-4: add tunnel+session when the tunnel exists (lead)

- **Lead:** ipl2tp.c ~770, adding a session to an existing tunnel together with the tunnel. Settled by
  `l2tp/err-dup-tunnel` (EEXIST, rc 2) for the tunnel part. The combined form is not a single command in ip
  7.2.0's grammar.
- **Status:** dropped. `ip l2tp add tunnel` and `add session` are separate commands, so there is no
  combined path to exit 0.

### L2-5: `invarg` texts and the cookie copy (note)

- **Site:** ipl2tp.c:577-681 (the `invarg` messages), :370-375 (`memcpy` of RTA_PAYLOAD bytes into
  `uint8_t cookie[8]`).
- **Outcome:** the cookie length is checked when ip parses its own argument (`cookie must be either 8 or 16 hex
  digits`, rc 255). The copy from the reply trusts the kernel's attribute length, and the kernel's policy caps
  the cookie at 8 bytes, so it can't overflow from a real kernel.
- **Pinning row:** `l2tp/err-cookie-len`.
- **Status:** note (no defect reachable from a kernel reply).

### L2-6: a duplicate session in a UDP tunnel is acked and hidden (kernel)

See `kernel-l2tp-duplicate-session-in-tunnel.md`. The second `ip l2tp add session tunnel_id 1 session_id 2` in
a UDP-encap tunnel exits 0 and creates a second device, while `show session` lists one. With `encap ip` it is
EEXIST. Pinned by `l2tp/dup-session-udp` and `l2tp/err-dup-session-ip`.

### L2-7: `add tunnel session ...` exits 0 when the tunnel create fails (lead)

- **Site:** ipl2tp.c:755-778 (`do_add`). parse_args (ipl2tp.c:713-716) takes both `tunnel` and `session` in one
  command, so the combined form L2-4 ruled out is in the grammar. do_add runs `ret = create_tunnel(&p);`, then,
  with `p.session` set, `ret = create_session(&p);`, overwriting the tunnel's -2 (ipl2tp.c:122-123) without
  looking at it.
- **Trigger:** tunnel 1 exists, then `ip l2tp add tunnel session tunnel_id 1 peer_tunnel_id 1 session_id 2
  peer_session_id 2 encap ip local 127.0.0.1 remote 127.0.0.1`.
- **Outcome (from the code):** the TUNNEL_CREATE is refused (`RTNETLINK answers: File exists`), the
  SESSION_CREATE still goes out and adds session 2 to the existing tunnel, and ip exits 0 after printing the
  error. A refused tunnel with a session the kernel then refuses exits 2 for the session alone.
- **Fix idea:** return after a failed create_tunnel, or keep the first failure in `ret`.
- **Pinning row:** none yet; wants a W4-style row for the combined form (with and without the existing tunnel).
- **goip:** sends both requests, as ip does (`TestL2tpWrite`, "corner: add a tunnel and its session in one
  run").
- **Status:** lead, from reading ipl2tp.c; not yet seen live.
