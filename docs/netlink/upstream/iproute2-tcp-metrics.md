# iproute2: `ip tcp_metrics` (TM)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W7 (`docs/netlink/coverage-status.md`, "Workbench breadth").

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/tcp_metrics.c), linux v7.4-rc4 (net/ipv4/tcp_metrics.c).
**Seen live:** workbench kernel 7.3.1, ip 7.2.0. Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/tcpm/`; each row's pre
step makes real connections over lo to 127.0.0.2, 127.0.0.3 and ::2, so the kernel saves metrics.

### TM1: `-j tcp_metrics show ADDR` prints text

- **Site:** tcp_metrics.c:496-503. The single-address path sends a get and calls `process_msg` without opening
  the JSON array that the dump path opens.
- **Trigger:** `ip -j tcp_metrics show 127.0.0.2`.
- **Outcome:** `127.0.0.2 age 0.136sec cwnd 10 rtt 37us rttvar 37us source 127.0.0.1`, rc 0. `ip -j tcp_metrics
  show` prints JSON.
- **Pinning row:** `tcpm/json-addr`.
- **goip:** to match ip's bytes.
- **Status:** confirmed. Cross-referenced from `iproute2-print-json-bugs.md`.

### TM2: the JSON key for fo_mss is `fopen_miss` (lead)

- **Site:** tcp_metrics.c:291: `print_uint(PRINT_ANY, "fopen_miss", " fo_mss %u", ...)`.
- **Status:** lead, read from the code. No workbench connection used TCP Fast Open, so no reply carries the
  attribute. A goip unit test with a crafted reply pins it.

### TM3: the SYN-drop timestamp is milliseconds, divided by 1e6 and labelled usec (lead)

- **Site:** tcp_metrics.c:300-307 prints `TCP_METRICS_ATTR_FOPEN_SYN_DROP_TS` as `ts / 1000000.` followed by
  `usec ago`. The kernel puts it in milliseconds (`jiffies_to_msecs`, net/ipv4/tcp_metrics.c:739).
- **Status:** lead, read from the code; no workbench reply carries it. A goip unit test with a crafted reply
  pins it.

### TM4: a miss on an exact address is an error, a miss on a prefix is not

- **Site:** tcp_metrics.c:490-505. An exact address is a get, and the kernel's ESRCH ends it with rc 2; a prefix
  is a dump filtered by ip, which finds nothing and exits 0.
- **Trigger:** `ip tcp_metrics show 10.9.9.9`; `ip tcp_metrics show 10.0.0.0/8`.
- **Outcome:** `RTNETLINK answers: No such process`, rc 2; and nothing, rc 0.
- **Pinning rows:** `tcpm/err-miss`, `tcpm/prefix-miss`.
- **Status:** confirmed (a consistency note).

### TM5: the spaced fallback key and dead TW_TS code (note)

- **Site:** tcp_metrics.c:132 and :272.
- **Status:** note only.
