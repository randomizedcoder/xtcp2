# iproute2: addrlabel, ntable, netconf and token (RA, RT, RN, RK)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W1 (`docs/netlink/coverage-status.md`, "Workbench breadth").
The leads came from the planning-time bug-class sweep; the workbench probes and the W1 capture rows settle them.

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipaddrlabel.c, ip/ipntable.c, ip/ipnetconf.c,
ip/iptoken.c). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

Each entry gives the site, the trigger, the outcome, the pinning row, goip's behaviour, and the status. Rows are
ids under `pkg/xtcpnl/testdata/7_3_1/ws/`. The kernel defect found on the way is in
`kernel-neigh-queue-len-unbounded.md` (RT5).

## addrlabel (ip/ipaddrlabel.c)

### RA1: `del` requires a label, and the kernel ignores it

- **Site:** usage, ipaddrlabel.c:39 (`[ label LABEL ]`, optional); `ipaddrlabel_modify` requires `label` for add
  and del alike (ipaddrlabel.c:172-175). The kernel's `ip6addrlbl_del` matches prefix, length and ifindex only.
- **Trigger:** `ip addrlabel add prefix 2001:db8::/32 label 100`, then `ip addrlabel del prefix 2001:db8::/32
  label 7`, and separately `ip addrlabel del prefix 2001:db8:3::1/128`.
- **Outcome:** the del with the wrong label is rc 0 and the entry is gone. The del with no label is refused
  before the wire: `Not enough information: "label" argument is required.`, rc 1.
- **Pinning rows:** `addrlabel/del-wrong-label` (corner), `addrlabel/err-del-nolabel` (negative).
- **goip:** matches ip (parity).
- **Status:** confirmed.

### RA2: an IPv4 or `any` prefix reaches the kernel

- **Site:** ipaddrlabel.c:154 (`get_prefix(&prefix, *argv, preferred_family)` with family unspec) and :180 (the
  message family is forced to AF_INET6 only after the prefix is parsed).
- **Trigger:** `ip addrlabel add prefix 10.0.0.0/8 label 5`; `ip addrlabel add prefix any label 3`.
- **Outcome:** both send RTM_NEWADDRLABEL with a 4-byte (or 0-byte) IFAL_ADDRESS. The kernel answers EINVAL
  with `Attribute failed policy validation`, rc 2. ip could refuse it before sending.
- **Pinning rows:** `addrlabel/err-add-v4`, `addrlabel/err-add-any`.
- **goip:** matches ip.
- **Status:** confirmed.

### RA3: exit codes disagree across paths

- **Trigger and outcome:** `list foo` and `flush foo` are rc 1, `add` with no label is rc 1, `help` and an
  unknown verb are rc 255, `label 0xffffffff` and `dev nosuch` are rc 255 (invarg), kernel refusals of add and
  del are rc 2, and a failed list dump (`ip -4 addrlabel list`, EOPNOTSUPP) is rc 255 after `Dump terminated`.
- **Pinning rows:** the `addrlabel/err-*` rows each pin their rc.
- **goip:** matches each rc.
- **Status:** confirmed (a consistency note, not a defect with a single fix).

### RA4: unknown and repeated words are silently accepted

- **Site:** the `ipaddrlabel_modify` loop (ipaddrlabel.c:149-166) has no `else` branch, and each keyword simply
  overwrites the previous value.
- **Trigger:** `ip addrlabel add prefix 2001:db8:b::/48 label 1 junk`; `... label 1 label 2`;
  `... prefix 2001:db8:5::/48 prefix 2001:db8:6::/48 label 1`.
- **Outcome:** all three are rc 0. `junk` is ignored, the last label wins, and the last prefix wins (the first
  is never added).
- **Pinning rows:** `addrlabel/junk-word`, `addrlabel/two-labels`, `addrlabel/two-prefixes`.
- **goip:** matches ip.
- **Status:** confirmed. New in W1; not one of the sweep's leads.

### RA5: `dev` and `label` refusals end in a blank line

- **Site:** ipaddrlabel.c:158 (`invarg("dev is invalid\n", *argv)`) and :163 (`invarg("label is invalid\n",
  *argv)`). `invarg` (lib/utils.c:822-826) adds its own newline.
- **Trigger:** `ip addrlabel add prefix 2001:db8:1::/48 dev nosuch label 1`; `... label foo`; `... label
  0xffffffff`.
- **Outcome:** `Error: argument "nosuch" is wrong: dev is invalid` followed by an empty line, rc 255. Cosmetic.
  One instance of the tree-wide `invarg("...\n")` class (`next-postings/tc-write/W23-netem-loss-newline/`
  counts 258 one-line sites), which is a separate cleanup.
- **Pinning rows:** `addrlabel/err-dev-nosuch`, `addrlabel/err-label-word`, `addrlabel/err-label-max` (their
  `ip.err` ends `\n\n`).
- **goip:** matches the exit code (255). stderr differs anyway (goip's `goip: ` prefix).
- **Status:** confirmed; not sent. Belongs with the tree-wide cleanup, not a patch of its own.

## ntable (ip/ipntable.c)

### RT1: `-s` prints last_flush and last_rand as local wall-clock times

- **Site:** ipntable.c:309-353.
- **Outcome:** `ip -s ntable show` prints `last_flush 2026-12-10 06:10:39 last_rand 2026-10-21 13:19:11`.
  These are absolute local times computed from an age, so the output changes every run. The age-0 `(error)`
  case is pinned by a unit test with a crafted NDTA_CONFIG.
- **Pinning rows:** `ntable/show-stats` (the capture), `TestNtableJSONTimes` (goip, crafted).
- **goip:** matches ip's format.
- **Status:** confirmed (format). The `(error)` case is pinned by `TestNtableJSONTimes`
  (internal/goip/obj_ntable_test.go). The ws replay sets GOIP_NOW to the capture's first record, so
  `ntable/show-stats` and `ntable/show-json-stats` reproduce byte for byte.

### RT5: the kernel accepts any `queue` and wraps it

See `kernel-neigh-queue-len-unbounded.md`. ip sends the u32 as given, and the kernel's byte conversion
overflows. The pinning row is `ntable/chg-queue-max`.

### Note: table-level parameters are refused outside init_net

`ip ntable change name arp_cache thresh1 0` in a non-init namespace gets ENOENT (`RTNETLINK answers: No such
file or directory`, rc 2). The kernel refuses table-wide values (thresh1-3, gc_int) outside init_net. That is by
design, but the message names no reason. Pinned by `ntable/err-chg-thresh-netns`. Not a bug.

## netconf (ip/ipnetconf.c)

### RN1: `-j -4 netconf show dev lo` prints text

- **Site:** ipnetconf.c:188-199 (the single-device path calls `print_netconf` without opening the JSON array).
- **Outcome:** text, rc 0. `ip -j netconf show` with no dev prints JSON.
- **Pinning row:** `netconf/json-dev-lo`.
- **goip:** matches ip's bytes (parity).
- **Status:** confirmed. Cross-referenced from `iproute2-print-json-bugs.md`.

### RN2: SUPPRESS_NLERR is never cleared (dropped)

- **Lead:** ipnetconf.c:201 sets `rth.flags = RTNL_HANDLE_F_SUPPRESS_NLERR` and never clears it, so a later
  batch command's `RTNETLINK answers` might go silent.
- **Test:** a batch file with `netconf show dev lo` followed by `addrlabel del prefix 2001:db8:99::/48 label 1`.
- **Outcome on ip 7.2.0:** `RTNETLINK answers: No such process` still prints, rc 1.
- **Status:** dropped (not reproduced on the workbench's ip).

### RN3: unknown words are ignored

- **Site:** ipnetconf.c:172-184.
- **Trigger:** `ip netconf show foo`; `ip netconf show dev d0 junk`.
- **Outcome:** rc 0, with the full dump or d0's lines respectively.
- **Pinning rows:** `netconf/junk-word`, `netconf/junk-after-dev`.
- **goip:** matches ip.
- **Status:** confirmed.

## token (ip/iptoken.c)

### RK1: a second token or a second dev is dropped

- **Site:** iptoken.c:96-150. A repeated `dev` keeps the first value, and unknown words are not refused.
- **Trigger:** `ip token set ::5 dev v0 dev v1`; `ip token set ::1 dev v0 junk`.
- **Outcome:** rc 0. v0 gets ::5 and v1 is untouched; `junk` is ignored.
- **Pinning rows:** `token/two-devs`, `token/junk-word`.
- **goip:** matches ip.
- **Status:** confirmed.

### RK2: the high 64 bits are dropped silently, and `any` sends an empty token

- **Site:** iptoken.c (no check), with the kernel at net/ipv6/addrconf.c (`inet6_set_iftoken` keeps the low 64
  bits).
- **Trigger:** `ip token set 2001:db8::1:2 dev v0`; `ip token set any dev v0`.
- **Outcome:** the first is rc 0 and reads back as `token ::0.1.0.2 dev v0`. The second sends a zero-length
  IFLA_INET6_TOKEN and gets EINVAL `Attribute failed policy validation`, rc 2.
- **Pinning rows:** `token/set-high-bits`, `token/err-set-any`.
- **goip:** matches ip.
- **Status:** confirmed.

### RK3: `del` ignores the value

- **Trigger:** with token ::5 on v0, `ip token del ::9 dev v0`.
- **Outcome:** rc 0, and the token is cleared to `::`.
- **Pinning row:** `token/del-other-value`.
- **goip:** matches ip.
- **Status:** confirmed.

### RK5: a `dev` refusal ends in a blank line

- **Site:** iptoken.c:100 (`iptoken_list`) and :144 (`iptoken_set`), both `invarg("dev is invalid\n",
  *argv)`. `invarg` adds its own newline. Same class as RA5.
- **Trigger:** `ip token get dev nosuch`; `ip token set ::1 dev nosuch`.
- **Outcome:** `Error: argument "nosuch" is wrong: dev is invalid` followed by an empty line, rc 255. Cosmetic.
- **Pinning rows:** `token/err-get-dev`, `token/err-set-dev`.
- **goip:** matches the exit code (255). stderr differs anyway (goip's `goip: ` prefix).
- **Status:** confirmed; not sent. Belongs with the tree-wide `invarg("...\n")` cleanup.

### Note: tokens print in the IPv4-compatible form

`::1:2` prints as `::0.1.0.2`. That is glibc's `inet_ntop` choosing the deprecated `::a.b.c.d` form for an
address whose top 96 bits are zero. It is not ip's code, but goip has to reproduce it. Pinned by `token/get`.
