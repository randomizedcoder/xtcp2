# iproute2: `ip vrf` (MV)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W3 (`docs/netlink/coverage-status.md`, "Workbench breadth").

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipvrf.c). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.
Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/vrf/`.

### MV1: `-j vrf show NAME` prints text

- **Site:** ipvrf.c:590-599. The NAME branch prints with `printf("%s %u\n", ...)` and never opens a JSON object.
- **Trigger:** `ip -j vrf show vrf0`.
- **Outcome:** `vrf0 10`, rc 0. `ip -j vrf show` with no name prints a JSON array.
- **Pinning row:** `vrf/json-name`.
- **goip:** to match ip's bytes.
- **Status:** confirmed. Cross-referenced from `iproute2-print-json-bugs.md`.

### MV2: the usage says `show [NAME] ...`, but two names exit through it

- **Site:** ipvrf.c:35 (usage `ip vrf show [NAME] ...`, which suggests a list) and :587-588 (more than one argument
  calls `usage()`).
- **Trigger:** `ip vrf show vrf0 vrf1`.
- **Outcome:** the usage on stderr, rc 255.
- **Pinning row:** `vrf/err-two-names`.
- **Status:** confirmed.

### MV3: filter fields that are never set (note)

- **Site:** ipvrf.c:525-540 test filter fields that no code path sets.
- **Status:** note only (dead code); no behaviour to pin.

### MV4: `Invalid VRF` exits 255, the usage's status

- **Site:** ipvrf.c:594-596 (`fprintf(stderr, "Invalid VRF\n"); return 1;`) and :620-621 (a failed link dump,
  `rc = 1`). do_cmd negates a command's return (ip/ip.c:131), so the positive 1 becomes exit -1, 255. The
  other objects return -1 for a refusal and exit 1.
- **Trigger:** `ip vrf show nosuch`; `ip vrf show d0` (a dummy, not a vrf).
- **Outcome:** `Invalid VRF` on stderr, rc 255: the same status as `ip vrf help`'s usage, so a script can't tell a
  missing VRF from a bad command line.
- **Pinning rows:** `vrf/err-nosuch`, `vrf/err-notvrf`.
- **goip:** matches ip, exit 255 (`ErrVrfInvalid`). It exited 1 before W3, read from the `return 1`.
- **Status:** confirmed. New in W3.

### MV5: `ip -6 vrf show` says no VRF is configured

- **Site:** `ipvrf_show` calls `ip_link_list`, which dumps links in `preferred_family`. For AF_INET6 the kernel answers
  with the IPv6 device dump, whose replies have no IFLA_LINKINFO, so `ipvrf_print` finds no VRF in any of them.
- **Trigger:** `ip link add red type vrf table 10; ip -6 vrf show`.
- **Expected:** `red 10`, as `ip vrf show`, `ip -4 vrf show` and `ip -6 vrf show red` print it.
- **Outcome:** `No VRF has been configured`, rc 0; `-j` prints `[]`.
- **Checked:** 2026-12-24, ip 7.3.0 on kernel 7.3.5, in `unshare -rn`; the code is the same at v7.3.0-88-gee771593.
- **Possible fix:** dump with AF_UNSPEC in `ipvrf_show`, whatever the family option.
- **goip:** matches ip.
- **Status:** confirmed. New in W17.

### Note: `ip vrf show default` names no device

`ip vrf show default` prints `default 254`, rc 0, although no device is called `default`. This is documented
behaviour (the default VRF is the main table), and pinned by `vrf/default` for goip's parity.
