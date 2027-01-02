# goip and iproute2 7.4.0: the failures and the plan

The full run on 2026-12-31 passed all 3,866 rows after the nine fixes.
On 2027-01-01 the full run after step 6 passed all 3,886 rows. The one l2tp
change goip cannot observe is [listed below](#changes-no-row-covers).

Three targeted runs passed against iproute2 7.4.0. PR #552 passed all 151 `batch,xfrm` rows,
PR #553 passed all 89 `batch,macsec,link_macsec_` rows, and PR #554 passed all 35 `l2tp` rows.

The 14 new rows cover `ip netns cookie`, `addr show proto NAME` (`41fdaa42`, `f3b3f5f9`),
the xfrm policy flag `cpu-acquire` (`00c996fa`), the error for an unknown `ip xfrm` object
(`b738a581`), the MACsec window and address fixes (`ffa34618`, `86a349b5`, `29e8e5d6`),
and the `l2tp del tunnel` refusal (`91f3ba52`).
The six additional rows cover VTI and VTI6 link indices, SEG6LOCAL argument order,
route and nexthop encapsulation sizes, and the status of `link afstats` in a batch.

The parity guest's `ip` moves from 7.3.0 to 7.4.0. This lists what differed from a goip
that copied 7.3.0, and how it was closed.

## The baseline run

2026-12-31, `ip` 7.4.0 against unchanged goip, 24-CPU host, 1 h 20 min 54 s.

| Rows | Count |
|---|---|
| pass | 3821 |
| fail | 41 |
| missing (no capture to compare) | 5 |
| total | 3867 |

The same matrix is 3867 of 3867 against 7.3.0. The 46 rows have 9 causes.

## The run after the fixes

2026-12-31 on `l2`, `ip` 7.4.0 against goip with F1 to F9 fixed, 1 h 20 min 13 s: 3866 of 3866 rows pass, none
missing, `GOIP_PARITY_OVERALL_PASS`.

The total is one lower because five rows went (F9) and four came: `fou_refused`, `ila_refused` and
`batx_refused_seg6`, which run refused commands in a batch beside a read, and `batx_netns_details` for the
`-d` cookie. No row covers the refused 65-byte secret (`c96b667d`); a unit test does.

## The run after step 6

2027-01-01 on `l2`, `ip` 7.4.0 against goip with every step in, 1 h 20 min 31 s: 3886 of 3886 rows pass, none
missing, `GOIP_PARITY_OVERALL_PASS`.

The gate compares facets, not raw text, unless a row is `Exact`. That hid one bug: `sr_hmac_show_64` passed while `ip`
printed 64 characters of the secret and goip 63. The row is `Exact` now. So the raw stdout of all 3886 rows was compared
too. In 46, `ip` differs from itself. 13 more differ from goip, none of them a goip bug:

| Rows | Why |
|---|---|
| `batx_neigh_dev`, `neigh_show`, `_dev`, `_details`, `_json`, `_v4`, `selx_neigh_nomaster`, `_unused` | same entries; goip sorts them |
| `monitor_link_carrier`, `monitor_rule_v4`, `monitor_stats_l3` | a multicast address expired during one run and not the other |
| `monitor_file_bond_partner_hibyte`, `_hionly` | goip runs these with the older release's setting, on purpose |

## The failures

### F1: `-p -j` array layout (33 rows)

- **ip 7.4.0:** every array element on its own line, `[]` with no space. `3047edd3`.
- **goip:** `[ {`, `},{`, `[ "UP","LOWER_UP" ]`, `[ ]`.
- 32 of the 33 differ only in whitespace. The other is F2's.
- **Where:** `internal/jsonw/layout.go`.
- **Rows:** `numx_opt_all`, `numx_opt_pretty`, and `numx_pretty_` +
  `addr`, `addr_dev`, `addr_none`, `addrlabel`, `ila`, `ioam_ns`, `ioam_schema`, `l2tp_session`, `l2tp_tunnel`,
  `link`, `link_br`, `link_detail`, `link_none`, `link_stats`, `macsec`, `maddr`, `mptcp_endpoint`, `mptcp_limits`,
  `mroute`, `neigh`, `netconf`, `nexthop`, `ntable`, `route`, `route_get`, `route_none`, `rule`, `seg6local`,
  `stats`, `token`, `vrf`

### F2: `-j mptcp limits show` is JSON (1 row, counted in F1)

- **ip 7.4.0:** `{"add_addr_accepted":0,"subflows":2}`, a bare object. `b8a425bf`.
- **goip:** the text form.
- **Where:** `internal/goip/obj_mptcp.go`. **Row:** `numx_pretty_mptcp_limits`

### F3: an l2tp session shows the previous one's cookie (3 rows)

- **ip 7.4.0:** a session with no cookie prints none. `c9a846de`.
- **goip:** copies the old carry-over.
- **Where:** `internal/goip/obj_l2tp.go`. **Rows:** `rd_l2tp_show_filter`, `rd_l2tp_show_stats`, `outm_o_l2tp_session`

### F4: `addr show proto N` keeps addresses with no protocol (1 row)

- **ip 7.4.0:** they are filtered out, so `lo` is not listed. `3fd60a38`.
- **Where:** `internal/goip/addr_filter.go`, `output_mode.go`. **Row:** `addr_show_sel_proto`

### F5: `encap xfrm` swallows the words after it (1 row)

- **ip 7.4.0:** stops at the unknown word, so `dev d0` is read and the route is sent. `4b1040c7`.
- **goip:** drops `dev d0`; its request differs.
- **Where:** `internal/goip/lwt_encap_srv6_args.go`. **Row:** `gw_xfrm_ng_001`

### F6: `netns list` has no cookie (1 row)

- **ip 7.4.0:** `"cookie":N` under `-j`, ` (cookie: N)` under `-d`. `3a4bcec7`.
- **Where:** `internal/goip/obj_netns_read.go`, `render/netns.go`. **Row:** `batx_netns_json`

### F7: the GRE key filter compares 16 bits (1 row)

- **ip 7.4.0:** compares the whole key, so key `0x10005` no longer matches `0x20005`. `d10c2e49`.
- **Where:** `internal/goip/xfrm_selector.go`. **Row:** `rd_xfrmobj_gre_key_filter`

### F8: `output-mark 0 mask M` loses the mark (1 row)

- **ip 7.4.0:** sends the 0 when there is a mask. `936619a6`.
- **Where:** `internal/goip/xfrm_state_write.go`. **Row:** `wr_xfrmobj_output_mark_0`

### F9: commands `ip` now refuses (5 rows, missing)

`ip` exits before sending the request, so the capture is under the row's floor of 4 datagrams and is thrown away.
Both goip and the row need to change.

| Row | ip 7.4.0 | Fix |
|---|---|---|
| `gw_seg6route6_ec_009` | refuses `hmac x` | `c61cbd2c` |
| `sr_hmac_set_long` | refuses a 65-byte secret | `c96b667d` |
| `fou_add_no_port`, `fou_add_no_type` | stop after the parse error | `fc948dd8` |
| `ila_add_no_loc` | stops after the parse error | `70526503` |

## Changes no row covers

The matrix passes on these because it never asks. From reading the 7.3.0 to 7.4.0 diff:

| Change | Commit |
|---|---|
| l2tp: stop after a failed tunnel add. goip hands its writes over and never sees the kernel refuse one, so it writes the session too | `e416a3e5` |
| xfrm: a truncated key prints `(ERROR truncated)` (no stock kernel sends one, so no row can) | `a631d8ba` |
| route: a 65024-byte flush buffer (the driver joins the datagrams) and a congctl lock with no name (`ip` cannot make one). goip has both, with unit tests | `2db51260`, `8d8b001c` |

## Plan

Each step: write the failing test first, change goip to 7.4.0, add matrix rows for the uncovered forms, and rerun
that section.

| Step | Work | Clears |
|---|---|---|
| 0 | Release knob: of the 7.4.0 changes, only the JSON layout has one, `jsonw.ArrayLines`, set by `GOIP_IP730` | done |
| 1 | JSON layout | F1: 32 rows, done |
| 2 | Small output changes: mptcp limits, l2tp cookie, addr proto | F2, F3, F4: 5 rows, done |
| 3 | Request changes: encap xfrm, GRE key, output-mark | F5, F7, F8: 3 rows, done |
| 4 | Refusals: goip refuses, and the 5 rows moved to batches or dropped | F9: 5 rows, done |
| 5 | netns cookies in `list`, and the new `ip netns cookie` command (`3f172fad`) | F6: 1 row, and 3 new, done |
| 6 | The uncovered changes, rows first | address: 3 new, xfrm: 3 new, macsec: 4 new, l2tp: 1 new, vti: 2 new, route and nexthop: 3 new, `link afstats`: 1 new, done |
| 7 | Full run clean; then the pin test, the manifest note and [coverage-status.md](coverage-status.md) | done |

The netns cookie rows need no mask: goip and both `ip` runs read the same namespaces.

Seen twice: a guest kernel message (`watchdog: BUG: soft lockup`) landed inside the capture blob on the serial
console, so the driver could not decode it. Removing those lines by hand recovered it. The drivers now read
the capture in pieces and read a spoiled piece again (`vmlib::fetch_pack`).

## Coverage beyond the matrix

From the [ledger](coverage-status.md#remaining), taken at 7.3.0: 207 known forms, 153 served, 41 for later, 13 left
out on purpose. The ledger is kept by hand. A check of 7.4.0's link kinds found two gaps it lacks: goip refuses the
options of `dsa` and `ipoib`.
