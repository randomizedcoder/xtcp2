# Netlink documentation

Everything about how xtcp2 talks to the kernel over netlink: the production
`inet_diag` read path, how its coverage compares to the reference Go netlink
library, and the roadmap for broadening that coverage.

If you are looking for the daemon as a whole, start at the
[documentation hub](../README.md).

## The documents

| Document | Read it for |
|---|---|
| [Netlink TCP collection](collection.md) | **Start here.** The production path: `inet_diag` dump requests, the 13 attribute deserializers, the `.pcap` fixture corpus and how to regenerate it. |
| [Non-blocking netlink](nonblocking.md) | The design for non-blocking socket reads — why the blocking `recvmsg` path bounds OS-thread scaling, and what replacing it involves. |
| [Netlink parsing comparison](parsing-comparison.md) | The audit: what `pkg/xtcpnl` parses versus `vishvananda/netlink`, message-type and attribute coverage on both sides, the two test strategies, and the prioritised gaps. |
| [Netlink coverage expansion](coverage-expansion.md) | The roadmap acting on that audit: the read-only constraint, the target subpackage layout, generalising the `nlmon` capture harness to every protocol family, and the eight phases. |
| [Netlink coverage status](coverage-status.md) | The live tracker: what has actually landed, the measured baseline, each phase's exit criteria, and the **goip ↔ `ip` parity** state — start at [parity at a glance](coverage-status.md#goip--ip-parity-at-a-glance). |
| [Route write path](route-write-path.md) | Design of goip's first write capability: generating route requests with per-route TCP tuning for byte-parity with iproute2. Dry-run support has landed; see [current coverage](coverage-status.md#write-path-route-writes-as-a-dry-run). |
| [Link write path](link-write-path.md) | The second write design, extending the route one: `ip link add/set/del` with a focus on bonding and LACP (802.3ad) — the bond `IFLA_INFO_DATA` encoder and decoder, and the two-namespace and two-microVM capture topologies in which LACP actually negotiates, so fixtures carry real partner state. Phases 0 to 8 landed: `goip link add/set/del` builds `ip`'s request byte for byte, as a dry run, the 21 write rows are gated in `goip-parity`, and the bond decode is green unchanged on a second corpus captured on virtio-net ports with the LACP partner in another VM. |
| [Address write path](addr-write-path.md) | The third write design, completing `ip address`: the show selectors (`to`, `scope`, flag filters, `label`, `master`/`vrf`/`nomaster`, `type`, `proto`, …), `-br` and `-o`, the four unread `IFA_*` attributes, and dry-run `addr add/change/replace/delete`, `flush`, `save`, `showdump` and `restore` to byte-parity with iproute2 — with the per-row address topologies (secondary, peer, label, lifetimes, tentative, dadfailed, stable-privacy) that give each a captured fixture. Every phase has landed ([status](addr-write-path-status.md)): the selectors, `-br`/`-o`, the writes, `flush` and `restore` are gated `goip-parity` rows, except `addr show dynamic`, whose lifetime ticks; `save` and `showdump` are checked offline against `ip`'s bytes, `showdump` because it sends no netlink. |
| [Address write path — implementation plan](addr-write-path-plan.md) | The address design's phases as 25 gated tasks (`A0-T01` … `A9-T03`): dependencies, files to deliver, the design test table each task owns, and the exact command that closes it. |
| [Address write path — status](addr-write-path-status.md) | The tracker for that plan: phase and task states, the four Phase 0 measurements, which task amends each flipped statement, and the verification ledger. |
| [goip parity: remaining gaps](goip-parity-gaps.md) | **Closed.** The October 2026 gap inventory: the objects goip did not run then, the missing verbs, and the generic netlink and XFRM families. What goip still refuses is in [the generated list](coverage-status.md#remaining). For each netlink message type `ip` uses, a measured count of nlmon pcaps, table-driven parse tests and parse benchmarks. The plan ran in three tiers: complete the capture corpus, then the parsers, then goip and the matrix. |
| [goip parity gaps — status](goip-parity-gaps-status.md) | **Closed.** The tracker for that plan: the next action, the state of each phase from C0 to G7, the task checklist, the verification ledger and the decision log. A phase is closed, and the assessment re-measured, in its last task PR. |
| [goip parity: link kinds](goip-link-kinds.md) | **Closed.** The plan after the gaps plan: every link kind a VM can create (bridge, the VLAN family, the UDP overlays, the IP tunnels and the rest), parsed, encoded and `-d`-rendered by goip, plus iproute2 7.2.0's `ip link set dev X inet …` devconf write. The per-kind inventory at `v7.2.0`, the exclusions, and the same three tiers: captures, parsers, then goip and the matrix. |
| [goip parity: link kinds — status](goip-link-kinds-status.md) | **Closed.** The tracker for that plan: the next action, the state of each phase from KC0 to KG5, the task checklist, the verification ledger and the decision log. |
| [genl clones](genl-clones.md) | The five generic-netlink increments (devlink, vdpa, fou, mptcp, tipc): captures → parser → table tests → read-only render clone → iproute2 bug hunt; [status](genl-clones-status.md). |
| [gobridge](gobridge.md) | Increment 6: the read-only `bridge` clone (link, vlan, vni, mst show), the shared `internal/wsreplay` core, and the bug-class sweep of `bridge/*.c`; [status](gobridge-status.md). |
| [goip parity: nl_mon event captures](goip-parity-events.md) | **Closed.** The plan after `goip-parity-next.md`: the event half of the corpus. The base notification families recaptured at 7.3.1 as workbench rows (the `nlmon-capture` oneshot is one kernel and every sync fix behind), the notification types no capture holds (nexthop buckets, netconf del, rule pairs, the altname `RTM_NEWLINK`), both iproute2 versions with `verdiff`, the offline `ip monitor file` replay of crafted blobs, and Tier UB: the three iproute2-bug notes the closed plan already cites but that do not exist, an upstream index, and a docs check that fails on a referenced note that is missing. |
| [goip parity: event captures — status](goip-parity-events-status.md) | **Closed.** The tracker for that plan: the next action, the phase states, the task checklist, the verification ledger and the decision log. |
| [goip parity: a concurrent matrix](goip-parity-workers.md) | **Phase 1 done: the row loop runs in the guest.** How to run the full parity matrix with a configurable number of workers and a queue: what collides between network namespaces and what does not, the guest-side runner, the phases, and what a concurrent run must show before it gates; [status](goip-parity-workers-status.md). |
| [goip and iproute2 7.4.0](goip-iproute2-7-4-0.md) | **In progress.** The parity target is `ip` 7.4.0 and the matrix is clean against it (3866 of 3866). The nine causes that broke 46 rows, how each was closed, and the 7.4.0 changes no row covers yet. |
| [Kernel network events: the export](events-export.md) | TODO-SOON §14, the plan the closed events arc points at: the five parsed event families (link, addr, route, neigh, rule) leave the process — a proto (the 2100–2500 blocks, kernel member spelling, presence pairs), a second `rtnlmon` consumer behind `-eventsEnable`/`-eventsDest` with a measured flush policy (rows, bytes, time — the record path's triggers plus the one it lacks), the ClickHouse table + MV on its own topic, and the epoch constant the self-test reads from the Go source; [status](events-export-status.md). |
| [vrf show NAME](vrf-show-name.md) | **Landed.** `goip vrf show NAME`, the refused `ipvrf_get_table` single lookup — the one netlink path left on the `vrf` object. Five tasks (VS0–VS4), each with its test table: pin the already-committed request bytes, the `VrfTableByName` accessor, the argv and output, the capture rows, and the three matrix rows — gated. |
| [vrf family forms](vrf-family-forms.md) | **Landed.** `goip -4/-6/-0 vrf show NAME`, the parked decision-8 family byte — the kernel resolves the name without consulting `ifi_family`, so the three forms are the 44-byte get with one byte changed. Three tasks (VF0–VF2): the captures with the family-byte pin, the guard deletion (the object change is one line), and the three matrix rows — gated. |
| [Upstream bug: bond partner state width](upstream/iproute2-bond-partner-state-width.md) | An iproute2 bug found while designing the link write path: `ip` reads the u16 `IFLA_BOND_SLAVE_AD_PARTNER_OPER_PORT_STATE` as a u8, so big-endian hosts always print `0 <>`. |

The last three are a chain — the audit finds the gaps, the roadmap decides the
order, the status document records reality. Read them in that order.

## The parity harness

The decoders have a second consumer besides the daemon: `cmd/goip`, an evolving
Go implementation of `ip` inspection commands and dry-run write requests,
and `cmd/goip-parity`, which drives
`ip` and `goip` against the same kernel and compares both the **netlink bytes
each sent** and the **text each printed**. It is the strongest evidence in the
tree that `pkg/xtcpnl` decodes what the kernel actually said, because the
reference is iproute2 itself rather than our reading of iproute2.

The number of commands compared and gated, per object, is in the generated table
at [parity at a glance](coverage-status.md#goip--ip-parity-at-a-glance), with
what "gated" costs to earn and the scope boundaries. The forms goip still
refuses are listed under [Remaining](coverage-status.md#remaining). The
comparator is `pkg/nlparity` (protocol level) and `internal/goipparity`
(command level); the accepted-divergence list is
`pkg/nlparity/goip-parity-allowlist.json`: descriptor numbers no two
processes share (`NETNSA_FD`, `IFLA_NET_NS_FD`), and its header comment is the doctrine for adding
to it.

```bash
nix run .#microvm-x86_64-goip-parity      # the live tier; needs /dev/kvm, not root
```

## Two constraints worth knowing up front

> **One live kernel write path, opted in.** Inspection sends read requests;
> the CLI's write verbs serialize dry-run requests for validation rather than
> applying them. The single exception is the treatment route actuator in
> [`internal/goip/actuate`](../../internal/goip/actuate), which installs
> host routes in a private table behind an explicit `enable_apply` setting
> ([tcp-controller.md](../tcp-controller.md#supported-routes-and-tcp-semantics)).

The original expansion plan's read-only constraint was narrowed as dry-run
write support landed. The first paths were `ip route` and `ip link` — see
[route-write-path.md](route-write-path.md) and
[link-write-path.md](link-write-path.md). Link-write Phase 4 landed the gate: the rtnetlink read path stays
`RTM_GET*`-only and test-enforced through `BuildRequest`, and a separate
`BuildWriteRequest` admits exactly `RTM_NEWROUTE`, `RTM_DELROUTE`,
`RTM_NEWLINK`, `RTM_DELLINK`, and, since the address design's Phase 4,
`RTM_NEWADDR` and `RTM_DELADDR`, and, since
[goip-parity-gaps.md](goip-parity-gaps.md)'s G3-T01, `RTM_NEWNEIGH` and
`RTM_DELNEIGH`, and, since its G3-T02, `RTM_NEWRULE` and `RTM_DELRULE`, and,
since its G3-T03, `RTM_NEWNEXTHOP` and `RTM_DELNEXTHOP`, and, since its G3-T04,
`RTM_NEWADDRLABEL` and `RTM_DELADDRLABEL`, and, since its G3-T05,
`RTM_SETNEIGHTBL` and `RTM_SETSTATS`, and, since its G3-T06,
`RTM_NEWLINKPROP` and `RTM_DELLINKPROP`. Requests built there are written to a file for
comparison and never sent by the CLI. The one path that does send is
`goip.NetlinkSource.ApplyRouteControl`, reached only by the treatment
actuator: it admits acknowledged `RTM_NEWROUTE`/`RTM_DELROUTE`/`RTM_NEWRULE`/
`RTM_DELRULE` requests built from `xtcpnl.RouteWrite` and `xtcpnl.RuleWrite`,
never from argv, and the actuator checks ownership and reads back after
every mutation.

Both dry runs have since landed on that gate: `goip link
add|set|change|replace|delete` and `goip route
add|change|replace|prepend|append|test|delete` build `ip`'s request
byte for byte and write it to `GOIP_WRITE_OUT`, as `goip neigh
add|change|replace|delete|flush`, `goip rule add|delete|flush|restore`,
`goip nexthop add|replace|delete|flush`, `goip addrlabel add|delete|flush`,
`goip ntable change`, `goip stats set` and `goip link property add|del`
now do too, and refuse with
`ErrWriteNotApplied` when the hook is unset.

Every write verb, and every write builder in `pkg/xtcpnl`, compiles only with
`-tags goip_write`, which `cmd/goip` and `cmd/goip-parity` alone are built
with. The daemons that serve `goip show` over HTTP (`xtcp2` and
`go-link-monitor`, at `/ip`) are built without it: `/ip` refuses a write verb
by name with 400, and behind that refusal the verb is `ErrWriteNotCompiled`,
with no encoder in the binary. The exception is the `treatment` tag, which
compiles the route and rule builders for the treatment actuator
(`internal/goip/actuate`) and nothing else of the write set.
`checks.no-write-encoders` proves that with `go list -deps` and
`go tool nm`; see [build flavors](../build-flavors.md#goip-write-verbs).

Supported families have expanded beyond those initial paths; the
[coverage tracker](coverage-status.md) records current supported operations.
Coverage of parsing and dry-run requests does not establish live mutation
support; the actuator's two route forms and one rule are the whole of it.
Broader action-taking is described in the
[network-control gRPC design](../design-network-control-grpc.md), which is a
proposal rather than an available service. Comparisons with libraries that
configure the kernel must preserve that distinction.

> **Test fixtures are real captures.** Positive fixtures are real `nlmon`
> captures of real kernel bytes, committed under
> `pkg/xtcpnl/testdata/<kernel>/`. Hand-assembled bytes are for truncation and
> malformed-input rows only.

A synthetic fixture encodes the author's belief about the layout, so the decoder
and its test can be wrong together and still pass. Generate fixtures with:

```bash
nix run .#microvm-x86_64-nlmon-capture         # events, hermetic microVM, no sudo
nix run .#microvm-x86_64-netlink-dump-capture  # dumps (RTM_GET* pairs), microVM, no sudo
nix run .#microvm-x86_64-link-write-capture    # write rows and readbacks, microVM, no sudo
```

Run them from the repo root, and pass `--out DIR` first: a run rewrites every
fixture it captures. `nix run .#capture-netlink-fixtures` captures the same
dumps on the host, but needs sudo and picks up other processes' traffic, so
`flake.nix` keeps it as a diagnostic fallback only. See
[collection.md](collection.md#regenerating-the-fixtures) for the mechanics and
[coverage-expansion.md](coverage-expansion.md#fixture-provenance-real-captures-not-hand-assembled-bytes)
for why it is a gate rather than a preference.

## Related, outside this directory

- [Integration testing](../integration-testing.md) — the QEMU microVM harness,
  including the `nlmon-capture` fixture generator.
- [Testing & quality](../testing-and-quality.md) — the multi-kernel fixture
  corpus and the custom audit tools.
- [Locality enrichment](../locality-enrichment.md) — the main consumer of the
  rtnetlink link/addr/route decoders.
- [Network namespaces](../network-namespaces.md) — why there is one netlink
  socket per namespace.
