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

### Note: `ip vrf show default` names no device

`ip vrf show default` prints `default 254`, rc 0, although no device is called `default`. This is documented
behaviour (the default VRF is the main table), and pinned by `vrf/default` for goip's parity.
