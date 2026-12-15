# Posting 23: `ip xfrm monitor nokeys` still prints keys

X12 of [iproute2-xfrm-print-paths.md](../../../iproute2-xfrm-print-paths.md): the monitor's `nokeys` word is threaded only to the report printer, so SA events print their keys anyway. **Drafted and verified, held: posting 22 (v3) and series 6 are in review** (series 5 was applied 2026-12-08).

Patch: `0001-ip-xfrm-hide-keys-in-monitor-SA-events-under-nokeys.patch` — +6/-2 across `ip/xfrm.h`, `ip/xfrm_state.c` and `ip/xfrm_monitor.c`: un-static the list's nokeys printer and use it for the monitor's SA cases. `Fixes: a6af9f2e6195` (2019).

## Verification (2026-12-08, `06b62d17`, host build)

- Stock: `ip xfrm monitor nokeys file <a NEWSA with an auth-trunc key>` prints `auth-trunc hmac(sha256) 0x01020304 128`; plain `monitor file` the same. The kernel's SA notify runs the dump's `copy_to_user_state_extra`, so a live monitor carries the key too.
- Patched: `nokeys` prints `auth-trunc hmac(sha256) <<Keys hidden>> 128`, as `state list nokeys` does; plain unchanged.
- checkpatch: 0 errors, 0 warnings. Siblings: `nokeys` reaches the report printer and the state list only; no other caller to thread.
