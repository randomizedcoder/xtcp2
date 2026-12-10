# Workbench breadth W1: rtnl configuration objects

W1 adds the first workbench captures of `ip addrlabel`, `ip ntable`, `ip netconf`, `ip token` and `ip netns`'s
nsid commands: 150 named nlcapgen rows (`tools/nlcapgen/matrix_rtcfg.go`), each classed positive, negative,
boundary or corner, captured on kernel 7.3.1 with ip 7.2.0 on two fresh boots.

- `pkg/xtcpnl` `TestWsRtcfgCorpus`: every reply decodes, and each printed entry, text or JSON, equals a decoded
  one.
- `internal/goip` `TestWsRtcfgGoip` (`testdata/ws-rtcfg.txt`): addrlabel 50 same / 12 differ, ntable 36 / 5,
  netconf 21 / 3, token 36 / 6, nsid 15 / 6 / 12 not replayed. What differs is stderr alone (goip's `goip: `
  prefix).

Upstream findings, recorded only:

- [iproute2-rtnl-config-objects.md](upstream/iproute2-rtnl-config-objects.md): RA1-RA5, RT1, RN1, RN3, RK1-RK3,
  RK5 confirmed; RN2 dropped.
- [iproute2-netns-nsid.md](upstream/iproute2-netns-nsid.md): RS1, RS4-RS6 confirmed; RS2, RS3 leads.
- [kernel-neigh-queue-len-unbounded.md](upstream/kernel-neigh-queue-len-unbounded.md): RT5.

W2 onwards are on the stacked `ws/breadth-w2` ... `ws/breadth-w7` branches; their ledger is
`docs/netlink/ws-breadth-status.md` there.
