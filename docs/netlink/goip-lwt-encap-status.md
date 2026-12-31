# goip ↔ `ip` lightweight-tunnel encap: implementation status

**Closed.** The live tracker is [coverage-status.md](coverage-status.md#remaining), with the waves in [ws-breadth-status.md](ws-breadth-status.md).

**Last updated:** 2026-11-04

**Summary:**
- The design and the task plan are in [goip-lwt-encap.md](goip-lwt-encap.md). This document tracks progress against them.
- The plan is written (DOC001). It follows [goip-live-forms.md](goip-live-forms.md), which is closed ([its status](goip-live-forms-status.md)). goip builds `encap` `mpls`, `ip` and `ip6`, with the tunnel options, for a route, a hop and a nexthop object. A 27-form `lwt` workbench family checks it, followed by goip-parity rows and a VM gate.

- LE1-T01 is done: `pkg/xtcpnl/xtcpnl_lwt_ip.go` encodes `encap ip` and `ip6`, with the geneve, vxlan and erspan options. `PutLwtEncap` covers it and `mpls`, and `EncodeLwtEncap` gives a route's or a hop's two `RouteAttr`s. The tunnel flags go out big-endian. `TestPutIPEncap`'s goldens are hand-built from the uapi numbers (V001–V003).
- LE1-T02 is done, and LE1 is closed: `lwtEncapArgs` in `internal/goip/lwt_encap_args.go` reads `encap mpls`, `ip` and `ip6` as `lwt_parse_encap` does, and the nexthop object's `encap` uses it (`ip`/`ip6` there still refuse until LE2-T02). `dst any` and `dst all` send an empty address, as `get_addr` gives them (V004–V006).
- LE2-T01 is done: a route's `encap` (`routeArmEncap`) and a hop's (`parseOneNh`) go where the keyword is, from `internal/goip/route_write_encap.go`. ip's two buffer bounds are refusals. O5's two fibt rows moved from `refuses` to `differs`, and the only difference is `ip`'s stack padding after a hop's `RTA_ENCAP_TYPE`, which LE3-T03 zeroes (V007–V009).
- LE2-T02 is done, and LE2 is closed: a nexthop object's `encap ip` and `ip6` are built, no longer `ErrNotImplemented`, through `EncodeLwtEncapAs` with `NHA_ENCAP` and `NHA_ENCAP_TYPE`, under the same `addraw_l` bound as a route. `mpls`'s rows are unchanged (V010–V012).
- LE3-T01 is done: `nlcapgen matrix -family lwt` writes 39 rows, the 27 forms (21 rc 0, 2 rc 2, 4 rc 255) and 12 duplicate adds, to `nix/microvms/workbench/lwt.rows.jsonl`. The plan's counts were corrected to these (V013–V015).
- LE3-T02 is done: two fresh-boot batches agree on all 39 rows, every rc as written, and the first is the corpus in `pkg/xtcpnl/testdata/7_3_0/ws/lwt*` (V016–V018). The runs' only byte differences are `ip`'s unzeroed padding, in three places LE3-T03's O5 zeroing has to reach.
- LE3-T03 is done, and LE3 is closed. O3 (`pkg/xtcpnl/xtcpnl_ws_lwt_test.go`) checks the 35 captured requests' encaps against their axes, and the 4 rc 255 rows send none. O5 has the four spaces: all 39 rows are `same`, and the two fibt rows moved from `differs` to `same`, now that `wsO5ZeroEncapPad` reaches a route's `RTA_ENCAP`, each hop's in `RTA_MULTIPATH`, and every nest inside them (V019–V021).
- LE4-T01 is done: 23 `gw_lwt*` goip-parity write rows, one per form and ip rc, picked by `TestGwLwtMatrixRows` from the `lwt` rows: the 21 rc 0 forms, and implicit null and geneve's 3 data bytes at rc 2. nlparity now compares `RTA_MULTIPATH` hop by hop past each hop's padding, since the captures show `ip`'s stack bytes after a hop's `RTA_ENCAP_TYPE`. The rows stay ungated until LE4-T02 (V022–V024).
- LE4-T02 is done, and LE4 and the plan are closed. The full run on the main merge, 5599e473, was clean (V025). On 84260fe2, two `--section route,nexthop` runs passed 124 of 124, all 23 `gw_lwt*` rows among them (V026). The full run with the rows gated passed 1330 of 1330 (V027). The 23 rows are in `gated_commands` and `TestAllowlistCommitted`'s earned list, and the GW matrix tables' gated check and `TestUngatedSurfaceIsNotVacuous` no longer skip `gw_lwt*` (V028–V029).

**Next action:** none in this plan. The other encap types, all but `bpf`, are planned in [goip-lwt-srv6.md](goip-lwt-srv6.md) and tracked in [its status doc](goip-lwt-srv6-status.md).

## Contents

- [Update rules](#update-rules)
- [Phase states](#phase-states)
- [Task checklist](#task-checklist)
- [Verification ledger](#verification-ledger)
- [Decision log](#decision-log)

## Update rules

- States are `not started`, `in progress`, `blocked`, `done` or `deferred`. There are no percentages.
- A task is `done` only when its "Done when" has passed and the evidence is in the [ledger](#verification-ledger).
- Evidence IDs (`V###` for code and VM runs, `DOC###` for docs) are immutable and append-only.
- Task IDs (`LEn-Tmm`) are never renumbered.

## Phase states

| Phase | Work | Closed by | State | Evidence |
|---|---|---|---|---|
| [LE1](goip-lwt-encap.md#le1--the-encoder) | the encoder | LE1-T02 | done | V001–V006 |
| [LE2](goip-lwt-encap.md#le2--goips-three-places) | route, hop, nexthop | LE2-T02 | done | V007–V012 |
| [LE3](goip-lwt-encap.md#le3--the-rows-the-captures-and-the-oracles) | rows, captures, O3, O5 | LE3-T03 | done | V013–V021 |
| [LE4](goip-lwt-encap.md#le4--the-matrix-rows-and-the-vm-gate) | matrix rows, VM gate | LE4-T02 | done | V022–V029 |

## Task checklist

| Done | Task | Work | State | Evidence |
|---|---|---|---|---|
| [x] | [LE1-T01](goip-lwt-encap.md#le1-t01-the-ip-and-ip6-encodings) | `ip`/`ip6` encodings | done | V001–V003 |
| [x] | [LE1-T02](goip-lwt-encap.md#le1-t02-lwtencapargs) | `lwtEncapArgs` | done | V004–V006 |
| [x] | [LE2-T01](goip-lwt-encap.md#le2-t01-a-route-and-a-hop) | a route and a hop | done | V007–V009 |
| [x] | [LE2-T02](goip-lwt-encap.md#le2-t02-a-nexthop-object) | a nexthop object | done | V010–V012 |
| [x] | [LE3-T01](goip-lwt-encap.md#le3-t01-the-lwt-family) | the `lwt` family | done | V013–V015 |
| [x] | [LE3-T02](goip-lwt-encap.md#le3-t02-capture) | capture, twice | done | V016–V018 |
| [x] | [LE3-T03](goip-lwt-encap.md#le3-t03-o3-and-o5) | O3 and O5 | done | V019–V021 |
| [x] | [LE4-T01](goip-lwt-encap.md#le4-t01-the-rows) | matrix rows | done | V022–V024 |
| [x] | [LE4-T02](goip-lwt-encap.md#le4-t02-the-vm-gate) | the VM gate | done | V025–V029 |

## Verification ledger

| ID | Date | Task | Check | Result | Commit |
|---|---|---|---|---|---|
| DOC001 | 2026-11-03 | plan | The plan and this status doc, from O5's two `refuses` rows and `ip` 7.2.0's `lwt_parse_encap`, `parse_encap_{mpls,ip,ip6}`, the option parsers, and the kernel's `ip_tun_build_state` and `nla_get_labels`. doccheck | task IDs one to one, the graph acyclic, no broken link or anchor | ee4bfcaa |
| V001 | 2026-11-03 | LE1-T01 | `go vet ./pkg/xtcpnl/`, `go test -count=1 ./pkg/xtcpnl/` | all pass: `TestPutIPEncap` (15 rows: `id` and `dst`; every scalar, then `FLAGS` bytes `00 0d`; IPv6's types; two geneve nests; vxlan; erspan's two and four fields; no flags; four refusals that write nothing; geneve with no data, no class, an empty `DATA`), `TestPutLwtEncap` (7 rows: each type, neither, both, the exact buffer, one byte short and room for the nest alone, which write nothing), `TestEncodeLwtEncap` (5 rows) | — |
| V002 | 2026-11-03 | LE1-T01 | mutation under `MemoryMax=6G`, `-run 'TestPutIPEncap\|TestPutLwtEncap\|TestEncodeLwtEncap'`: the flags written before the items; the flags little-endian; `INDEX` little-endian; `NLA_F_NESTED` dropped from an option nest | 4 of 4 killed (1, 1, 2 and 7 failing subtests) | — |
| V003 | 2026-11-03 | LE1-T01 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | all pass first time | — |
| V004 | 2026-11-03 | LE1-T02 | `go vet`, `go test -count=1 -race ./internal/goip/... ./pkg/xtcpnl/ ./internal/goipparity/` | all pass: `TestLwtEncapArgs` (32 rows: mpls one label and a stack with ttl; ip's id and dst, every scalar with the flags in any order; ip6's tc and hoplimit; two geneve options; erspan; vxlan base 0; an unknown word ending the type; ip reading to the end; ten refusals with `ip`'s messages; three boundaries of a missing word; tos base 16 and by name; odd-length data; empty geneve fields; geneve base 0; `dst any`; a first unknown word; help; seg6 not implemented), and `TestPutIPEncap`'s new 16th row, `dst any` as an empty attribute | — |
| V005 | 2026-11-03 | LE1-T02 | mutation under `MemoryMax=6G`, `-run TestLwtEncapArgs`: geneve data `strlen/2` rounded up; a second option word accepted; geneve's class read base 16 | 3 of 3 killed | — |
| V006 | 2026-11-03 | LE1-T02 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | pass after goconst's 7 findings were fixed by reusing `tnlKeyKey`, `kindKeyHoplimit` and `greSeq`, and adding `lwtKeyCsum` | 62f0808b |
| V007 | 2026-11-03 | LE2-T01 | `go vet`, `go test -count=1 -race ./internal/goip/... ./pkg/xtcpnl/ ./internal/goipparity/`, and O5's golden regenerated | all pass: `TestRouteWriteEncap` (15 rows: encap before and after `via`; ip on a dev route; ip6 on an IPv6 route; a hop's encap in its hop; a hop's mpls stack and ttl; `as` in a hop; a bad type in a hop; seg6 not implemented; an encap filling `addraw_l`'s 1024 bytes and one 4 bytes over; a hop over 4096; the route's earlier attributes and the earlier hops counting to the bounds; metric after the encap). The refusal rows in `TestParseRouteWriteArgs`, `TestRunRouteWrite` and `TestRouteWriteMultipath` now use `ttl-propagate` and `as`. O5: `fib_notify_test-001` and `fib6_notify_test-001` from `refuses` to `differs` on `RTA_MULTIPATH`; the capture's hops differ from goip's only in the 2 padding bytes after `RTA_ENCAP_TYPE` (`40 86` in one hop, zero in the rest) | — |
| V008 | 2026-11-03 | LE2-T01 | mutation under `MemoryMax=6G`, `-run TestRouteWriteEncap`: a route's encap put before its earlier attributes; a hop's encap put on the route; the earlier hops left out of a hop's bound; the route's attributes left out of its bound | 4 of 4 killed (6, 3, 1 and 2 failing rows) | — |
| V009 | 2026-11-03 | LE2-T01 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | all pass first time | 41e07d2d |
| V010 | 2026-11-03 | LE2-T02 | `go vet`, `go test -count=1 -race ./internal/goip/... ./pkg/xtcpnl/ ./internal/goipparity/` | all pass: `TestNexthopWriteEncapIP` (10 rows: ip's id and dst with the gateway and dev; ip6's tc, hoplimit and key with the flags last; the encap after the gateway; an erspan option; tos twice; an IPv4 dst in ip6; seg6 not implemented; an encap filling `addraw_l`'s 1024 bytes and one 4 bytes over; an id before the encap counting to the bound). `TestNexthopWriteEncapMpls` keeps its mpls rows; its other-type row, and `TestParseNexthopWriteArgs`' and `TestNexthopShowRefusals`' refusal rows, now use `seg6`. `TestEncodeLwtEncap` has a 6th row, a nexthop's two types. O5's golden unchanged | — |
| V011 | 2026-11-03 | LE2-T02 | mutation under `MemoryMax=6G`, `-run 'TestNexthopWriteEncap\|TestParseNexthopWriteArgs'`: the attributes before the encap left out of its bound; the header left out; `NHA_ENCAP` and `NHA_ENCAP_TYPE` swapped | 3 of 3 killed (1, 2 and 15 failing rows) | — |
| V012 | 2026-11-03 | LE2-T02 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | all pass first time | 0dc0d9a0 |
| V013 | 2026-11-03 | LE3-T01 | `go vet ./tools/nlcapgen/`, `go test -count=1 ./tools/nlcapgen/`; `nlcapgen matrix -family lwt -seed 1 -random 0` | all pass: `TestLwtSpaces` (30 rows and 5 checks: each of the 27 forms' cmd and rc, and three duplicates; the 27 forms and 12 duplicates, with 21, 2 and 4 forms at rc 0, 2 and 255; every setup step `ip` with no tolerated status; every row's `kwNhModules`; a nexthop's `id` apart from the tunnel's `tun_id`; the same bytes twice). The rows file regenerates to the committed bytes, and `TestWsCorpus*` is unchanged with no captures yet | — |
| V014 | 2026-11-03 | LE3-T01 | mutation under `MemoryMax=6G`, `-run TestLwtSpaces`: the modules dropped; the base-0 geneve form written in hex; a nexthop's id under another fact name; the type-last form's rc 2 | 4 of 4 killed | — |
| V015 | 2026-11-03 | LE3-T01 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | all pass first time | b049bd16 |
| V016 | 2026-11-03 | LE3-T02 | `nix run .#nlcap-ws -- up`, `batch nix/microvms/workbench/lwt.rows.jsonl --out <scratch>/lwt1`, `down` (guest 7.3.0, iproute2 7.2.0) | `NLCAP_BATCH_DONE rows=39 ok=39 not_ok=0`: every rc as written, so no expectation needed correcting. The refusals' messages: `Implicit NULL Label (3) can not be used in encapsulation.`; geneve's 3 data bytes a bare `Invalid argument` (no extack); `either "opts" is duplicate, or "vxlan_opts" is garbage.`; `"encap type" value is invalid` for a route's and a hop's `foo`; `argument "encap type" is required`; `File exists` for the 12 duplicates | — |
| V017 | 2026-11-03 | LE3-T02 | the same on a second fresh boot into `lwt2`; each row's `ip.rc` and its `ip.pcap` message types compared with the first's, then each request's bytes with seq and pid blanked | 39 of 39 the same rc and types; 0 rows differ. The bytes differ in 6 requests, all in padding `ip` doesn't zero: after the second hop's `RTA_ENCAP_TYPE` (`lwthop/ec-002` and its duplicate), after `RTA_ENCAP_TYPE` on a route (`lwtroute6/ec-002` and its duplicate), and after geneve's `CLASS` and `TYPE` inside `NHA_ENCAP` (`lwtnh/ec-003` and its duplicate) | — |
| V018 | 2026-11-03 | LE3-T02 | `lwt1` copied to `pkg/xtcpnl/testdata/7_3_0/ws/`; `go test -count=1 -race ./pkg/xtcpnl/ ./internal/goip/... ./internal/goipparity/ ./tools/nlcapgen/ ./pkg/nlparity/`; lint-baseline and netlink-audit in a worktree with the captures | all pass; `TestWsCorpusRows` runs the 39 new rows (O1/O2). The captures are 1.0 MB | e536f98c |
| V019 | 2026-11-03 | LE3-T03 | `go vet`, `go test -count=1 -race ./pkg/xtcpnl/ ./internal/goip/... ./internal/goipparity/ ./tools/nlcapgen/ ./pkg/nlparity/`, and O5's golden regenerated | all pass: `TestLwtProblem` (21 rows: mpls's stack and ttl, ttl 0, and ttl 0 not sent; ip's every scalar and flags; the flags and the id little-endian; the wrong encap type; two geneve options and a class little-endian; vxlan's gbp; erspan's ver and index, and its INDEX little-endian; an option kind not the axis; ip6's 16-byte dst; the second hop's encap; a hop's encap on the route; no second hop; a nexthop's id apart from the tunnel's; an axis with no check; a space not in the family; a body shorter than its header). `TestWsLwtCorpus`: 35 requests checked, the 4 rc 255 rows sent none. `TestWsO5ZeroEncapPad` (12 rows; 5 new: a route's encap and its type; a geneve option's padding two nests down; a hop's padding, its other bytes kept; a route's other attribute's padding left; a hop longer than `RTA_MULTIPATH`). O5's golden: the four spaces' summaries (18, 8, 7 and 6 `same`), fibt's two rows gone from `differs`, encap padding zeroed in 28 rows (from 4); no other row moved | — |
| V020 | 2026-11-03 | LE3-T03 | mutation under `MemoryMax=6G`: the hop padding left; a route's `RTA_ENCAP` not zeroed; O3's flags check dropped; O3 reading erspan's `INDEX` little-endian | 4 of 4 killed (3, 5, 2 and 5 failing tests) | — |
| V021 | 2026-11-03 | LE3-T03 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell | all pass first time | 6fc6a09e |
| V022 | 2026-11-03 | LE4-T01 | `go vet`, `go test -count=1 -race ./internal/goipparity/ ./pkg/nlparity/ ./internal/goip/ ./pkg/xtcpnl/` | all pass. `TestGwLwtMatrixRows` (21 forms and 8 checks): each form's pick, 23 `lwt` rows (12 `lwtroute4`, 5 `lwtroute6`, 3 `lwthop`, 3 `lwtnh`); the dups passed over, as they repeat their form's argv; every floor 4, the `ip.pcap` record count; every setup GW5's d0. `TestSameHopsPastPadding` (12 rows: the encap type's padding, as `lwthop/ec-002`'s; padding inside a hop's encap nest; the second hop's; the gateway, the weight and the ifindex differing; a hop more; the attributes reordered; two empty payloads; an `rtnh_len` past the payload; one side shorter; too short for an `rtnexthop`) and `TestDiffAttrsHopPadding` (4 rows: padding alone no finding in a route, a value one, the same bytes in a link message compared whole). `TestUngatedSurfaceIsNotVacuous` and the gated check skip `gw_lwt*` until LE4-T02 | 84260fe2 |
| V023 | 2026-11-03 | LE4-T01 | mutation under `MemoryMax=6G`: a hop row's floor one short; the nexthop geneve row dropped from `commands.go`; `sameHopsPastPadding` not called; the `rtnexthop` header not compared. A fifth, the both-hops form's regex broadened, survived as equivalent: the first match by id is still `lwthop/ec-002` | 4 of 4 killed (2, 2, 2 and 3 failures) | 84260fe2 |
| V024 | 2026-11-03 | LE4-T01 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell over the added lines | all pass first time | 84260fe2 |
| V025 | 2026-11-04 | LE4-T02 | full goip-parity run (`nix run .#microvm-x86_64-goip-parity -- --timeout 12000`) on 5599e473, the main merge | 1307 of 1307 `GOIP_PARITY_PASS`; `GOIP_PARITY_OVERALL_PASS`, `GOIP_PARITY_UNGATED_CLEAN` | 5599e473 |
| V026 | 2026-11-04 | LE4-T02 | `--section route,nexthop` goip-parity run, twice, on 84260fe2 | both 124 of 124 `GOIP_PARITY_PASS`, the 23 `gw_lwt*` rows among them; `GOIP_PARITY_OVERALL_PASS`, `GOIP_PARITY_UNGATED_CLEAN` both times | 84260fe2 |
| V027 | 2026-11-04 | LE4-T02 | full goip-parity run with the 23 rows gated | 1330 of 1330 `GOIP_PARITY_PASS`, the 23 among them; `GOIP_PARITY_OVERALL_PASS`, `GOIP_PARITY_UNGATED_CLEAN` | — |
| V028 | 2026-11-04 | LE4-T02 | `go vet`, `go test -count=1 -race ./internal/goipparity/ ./pkg/nlparity/`; mutation under `MemoryMax=6G`: `nexthop add id 62 …` taken out of `gated_commands` | all pass; the mutant killed (`TestGwLwtMatrixRows`, `TestUngatedSurfaceIsNotVacuous`, `TestAllowlistCommitted`) | — |
| V029 | 2026-11-04 | LE4-T02 | lint-baseline, then netlink-audit, in a worktree of the task's diff; codespell over the added lines | all pass first time | — |

## Decision log

- **`mpls`, `ip` and `ip6` first, with their options.** They're the types goip's corpus already has (`kwnh`, the two fibt rows), and they share one grammar. The others each bring a structure of their own and get a follow-on plan, in the selftests' order of use.
- **One encoder for three places.** A route's, a hop's and a nexthop's encap are the same `lwt_parse_encap` writing to different attribute types. A single `lwtEncapArgs` keeps their parsing identical, as `ip`'s is.
- **goip refuses an encap over `ip`'s 1024-byte route bound, rather than dropping it.** `ip` prints `addraw_l`'s error and sends the route without its encap, because `iproute_modify` ignores the return. Sending a route the user didn't ask for isn't parity worth having. No form reaches the bound.
- **The tunnel flags are big-endian.** `TUNNEL_KEY`, `TUNNEL_CSUM` and `TUNNEL_SEQ` are `__cpu_to_be16`, and `rta_addattr16` writes them as they are, so `key csum seq` sends bytes `00 0d`.
- **Refusals exit 1, as goip's other route and nexthop arms do.** `ip` exits 255 for them; goip's `invargErr` wraps `ErrInvalidArgument`, and only `ErrLinkUsage` maps to 255. So an encap refusal is an O5 row, not a goip-parity pick.
- **geneve's class and type are base 0, like `ip`'s `get_be16` and `get_u8`.** `0102` is octal 66 and `80` is decimal, so the plan's forms write `0x0102:0x80`, and a corner form keeps the base-0 reading.
- **`any` and `all` send an empty address.** `get_addr` gives them a bytelen of 0, and `rta_addattr_l` sends that as an attribute with no payload. `PutIPEncap` accepts an empty `Addr` for DST and SRC.
- **No `getBe*` helpers.** goip reads with its `getU16`/`getU32`/`getU64`, and xtcpnl writes big-endian, so the byte swap lives in one place.
- **A route's bound is `addraw_l`'s, which counts the request so far.** `addraw_l(&req.n, 1024, …)` checks the aligned message length plus the encap against 1024, so the header, the rtmsg and every attribute before `encap` count, which is tighter than the 1020 bytes `buf[1024]` holds. goip refuses with `addraw_l`'s message; `ip` prints it and sends the route without the encap.
- **A hop's bound is what is left of `parse_nexthops`' 4096 bytes.** The `RTA_MULTIPATH` header, the earlier hops, this hop's `rtnexthop` and its attributes so far count. Over it, `parse_one_nh` fails and `ip` exits 255 with "Error: cannot parse nexthop"; goip refuses with the same text, and exits 1 as its other refusals do.
- **LE2's capture rows wait for LE3.** The plan's "each `lwtroute4`, `lwtroute6`, `lwthop` form" (LE2-T01) and "each `lwtnh` form" (LE2-T02), byte for byte, need the captures LE3-T02 makes, so LE3-T03's O5 rows check those forms, and `TestRouteWriteEncap`'s and `TestNexthopWriteEncapIP`'s expected bytes are hand-built.
- **A nexthop object's bound is a route's.** `ipnh_modify`'s encap is the same `buf[1024]` and `addraw_l(&req.n, 1024, …)`, so the header, the nhmsg and the attributes before `encap` count. `EncodeLwtEncapAs` gives the encoder the two `NHA_*` types, so the three places share one encoder.
- **The plan's counts were off by the base-0 form.** Adding "`ip` `geneve_opts`, base 0" made 27 forms but moved the count to rc 2 rather than rc 0; the forms are 21 at rc 0, 2 at rc 2 (implicit null, geneve data of 3 bytes) and 4 at rc 255. `deriveDupGone` takes three duplicates from each of the four spaces, 12, not "up to 9".
- **A tunnel's id is `tun_id` in the axes.** `LWTUNNEL_IP_ID` and a nexthop object's own id are both `id` on the command line. With both under `id`, `nhHasID` took the tunnel's 1 for the nexthop's and skipped `ip6`'s duplicate, which has no tunnel id. O3 reads `tun_id` and `hopN_tun_id`.
- **O5's zeroing has to reach inside the options.** The second boot's bytes differ from the first's in the padding after geneve's `CLASS` (2 bytes) and `TYPE` (3 bytes), two nests below `NHA_ENCAP`, as well as after a route's and a hop's `RTA_ENCAP_TYPE`. So `wsO5ZeroSubPad`, which walked one level, now recurses into every `NLA_F_NESTED` attribute inside the encap (LE3-T03).
- **O5 calls an rc 255 encap refusal `same`.** `ip` exits 255 and goip 1 (`invargErr`), and neither sends a request, which is what O5 compares. So the four rc 255 forms can be O5 rows but not goip-parity picks, which need goip to exit 0.
- **nlparity learned `RTA_MULTIPATH`'s hops before the VM run, not after.** The plan said to check `samePastPadding` on a hop row first. But `RTA_MULTIPATH` isn't `NLA_F_NESTED`, so the hop's bytes are compared whole, and the captures already show the two bytes after a hop's `RTA_ENCAP_TYPE` vary (`40 86` in fibt's, and between `lwthop/ec-002`'s two boots). A hop row would pass or fail by the stack's luck. `sameHopsPastPadding` compares each `rtnexthop` header exactly and its attributes past their padding, in route messages only.
- **The full run had the rows gated, as LF3-T02's did.** The plan puts the full run before gating. With the 23 rows in `gated_commands`, a finding on one fails the run rather than being reported as ungated, so a clean run with them gated also covers the plan's order.
