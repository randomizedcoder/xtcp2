# kernel: `RTM_GETNSID` answers EINVAL at random under netns churn (NS1, lead)

**Status:** lead. Seen live, mechanism unproven. Recorded only; nothing has been sent anywhere.

**Found:** 2026-11-24 (V380 in [goip-parity-events-status.md](../goip-parity-events-status.md)), while capturing
`ip monitor` events on the workbench. Indexed here 2026-12-24.

**Code checked:** linux v7.4-rc4 (net/core/net_namespace.c); iproute2 v7.3.0-88-gee771593 (ip/ipnetns.c).
**Seen live:** workbench kernel 7.3.1.

### NS1: a self-nsid that is assigned is still answered EINVAL

- **Site:** `rtnl_net_getid`. The request is `ipnetns_have_nsid`'s (ip/ipnetns.c): `RTM_GETNSID` with a
  `NETNSA_FD` of `/proc/self/ns/net`.
- **Trigger:** `ip monitor` starting in a namespace whose own nsid is assigned, while other jobs run
  `ip netns add`, `set` and `del`. One nsid-del row and seven anycast copies as an 8-row batch gave EINVAL on two
  of the eight in one run. Eight copies without the netns row gave none.
- **Expected:** an `RTM_NEWNSID` with the id. `ip netns list-id` in the same window still showed it.
- **Outcome:** `NLMSG_ERROR` EINVAL.
- **Effect:** `ip monitor` takes EINVAL for a kernel without the message, so it doesn't name namespaces.
- **What the code says:** an unassigned id is not an error there: `rtnl_net_getid` puts `peernet2id`'s answer in
  the reply. Its own `-EINVAL` is for a request with no namespace attribute, which this one has. The rest comes
  from `rtnl_net_valid_getid_req`, `get_net_ns_by_fd` or the fill. None of them was traced, and `unhash_nsid`
  holds each table's `nsid_lock`, so a torn walk doesn't explain it.
- **May be wrong:** the trigger could be the workbench and not the kernel, for example a job running in a
  namespace that is being torn down, or an fd that isn't the one expected.
- **Next step:** trace `rtnl_net_getid`'s return and extack during the 8-row batch.
- **goip:** not affected. Every `ev` capture row is serial and assigns its own nsid first.
- **Status:** lead.
