# Kernel: a UDP-encap L2TPv3 tunnel accepts the same session id twice, and the dump hides the second (L2-6)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-09, in workbench breadth wave W4 (the `l2tp` capture family, row `l2tp/err-dup-session`). The
id is L2-6 in `iproute2-l2tp.md`.

**Code checked:** linux v7.4-rc4. **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

In a UDP-encapsulated L2TPv3 tunnel, `L2TP_CMD_SESSION_CREATE` for a session id the same tunnel already has
succeeds. It creates a second session (and a second `l2tpethN` device), but the session dump shows only one.
Each `del session` with that id removes one of the two, so the first del appears to do nothing to the dump. In
an IP-encapsulated tunnel the same add is EEXIST.

## Code (v7.4-rc4)

- `l2tp_session_register` (net/l2tp/l2tp_core.c:562-630): for L2TPv3, `idr_alloc_u32` on
  `l2tp_v3_session_idr` fails with -ENOSPC when the id is taken. For a UDP-encap tunnel it then calls
  `l2tp_session_collision_add` (:587-592), which exists so that *different* UDP tunnels can reuse a session id
  ("IP encap expects session IDs to be globally unique, while UDP encap doesn't", :582-586).
- `l2tp_session_collision_add` (:480-521) refuses only when the existing session is in an IP-encap tunnel
  (:491-493). It never checks whether the existing session is in the *same* tunnel, so a same-tunnel duplicate
  joins the collision list and is added to the tunnel's `session_list` (:607-608).
- The IDR keeps pointing at the first session (`if (!other_session) idr_replace(...)`, :611-613). The dump walks
  the IDR (`l2tp_v3_session_get_next`, :372), so the duplicate is never listed.
- `l2tp_session_collision_del` (:524-560) swaps the IDR entry to the remaining session on delete, which is why
  the second del removes the second session.

## Trigger

In a fresh network namespace with `lo` up:

```
ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 5000
ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2     # rc 0, l2tpeth0
ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2     # rc 0, l2tpeth1
ip -br link | grep l2tp                                            # l2tpeth0 and l2tpeth1
ip l2tp show session | grep -c Session                             # 1
ip l2tp del session tunnel_id 1 session_id 2                       # rc 0; l2tpeth1 gone, dump still 1
ip l2tp del session tunnel_id 1 session_id 2                       # rc 0; dump 0
```

With `encap ip` the second add is `RTNETLINK answers: File exists`, rc 2.

## Pinning row

- `l2tp/err-dup-session`: the second add of session 2 is acked (rc 0), and the sessions readback lists one
  session.

## goip

goip sends what ip sends and prints the kernel's reply. It matches ip, and this is not goip's to fix.
