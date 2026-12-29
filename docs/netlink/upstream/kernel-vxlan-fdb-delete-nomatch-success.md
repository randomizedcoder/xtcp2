# Kernel: a vxlan fdb delete whose remote matches nothing returns success (K62)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-06, in the gobridge increment 29 capture (29C, `docs/netlink/gobridge-status.md` V133). The
kernel notes for the `bridge fdb` writes, K54–K69, are in [iproute2-bridge-write.md](iproute2-bridge-write.md);
this one is K62.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `292ac9b693fa` (2026-12-06), where
`drivers/net/vxlan/vxlan_core.c`'s newest commit is `7308ef8b4a67` (already in rc4), so `__vxlan_fdb_delete` is
unchanged. **Seen live:** workbench kernel 7.3.1, `bridge` 7.2.0.

## Summary

A vxlan fdb entry holds a list of remotes, each {dst, port, vni, ifindex}. `bridge fdb del MAC dev vx0 dst IP`
deletes one remote. When the MAC exists but no remote matches all four fields, the kernel returns 0. The user
gets an ack, nothing is deleted, and no notification is sent.

The four fields fill in from the device when absent. A delete that names the remote's `dst` but not the `port` it
was added with is matched against the device's port and misses. So `del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2`,
for a remote added with `port 4790 vni 200 via d5`, acks and leaves it in place. Only a delete that repeats every
field removes it. A MAC that does not exist gets ENOENT, so the two failures disagree: one says "no such entry",
the other says "done".

## Code (v7.4-rc4, `drivers/net/vxlan/vxlan_core.c`)

- `__vxlan_fdb_delete` (1288-1319):
  ```c
  int err = -ENOENT;
  f = vxlan_find_mac(vxlan, addr, src_vni);
  if (!f)
          return err;
  if (!vxlan_addr_any(&ip)) {
          rd = vxlan_fdb_find_rdst(f, &ip, port, vni, ifindex);
          if (!rd)
                  goto out;
  }
  ...
  out:
          return 0;
  ```
  The `goto out` for a missing remote lands on `return 0`.
- `vxlan_fdb_find_rdst` (432-447) requires the address, port, vni and ifindex all to match.
- `vxlan_fdb_parse` (1155-1218) fills an absent port, vni and ifindex from the device's config, so a partial
  delete is compared against values the user never typed.
- `vxlan_fdb_delete` (1322-1348) sets `*notified` only when the call returned 0 and treats the no-op the same as a
  real delete.

## Seen live

The fixture is `fdbVxFix`: vx0 `id 100 dstport 4789`, with the all-zero MAC holding the remotes 192.0.2.1 and
192.0.2.2 `port 4790 vni 200 via d5`.

| row | command | result |
|---|---|---|
| `brfdbwrite/ec-072` | `fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2` | acked; both remotes remain |
| `brfdbwrite/ec-074` | `fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.99` | acked; both remotes remain |
| `brfdbwrite/ec-073` | `fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2 port 4790 vni 200 via d5` | acked; the remote is gone |
| `brfdbwrite/ng-032` | `fdb del 02:00:00:00:0c:70 dev vx0` (no such MAC) | `RTNETLINK answers: No such file or directory` |

Two batches on one boot gave identical results.

## Fix sketch

Return `-ENOENT` (with an extack such as "remote not found") when a remote was named and none matched, as is
already done for a missing MAC.

## Bug-class candidates (for the user; `bug-classes.md` is untouched)

- A kernel delete that reports success while doing nothing.
- Defaults filled into a match key, so a partial key silently matches nothing.

## Question 1 (2026-12-29): would a maintainer take this as a bug?

**Probably not without a user. Parked, not drafted.** The `goto out` to `return 0` for a remote that matches
nothing dates from Mike Rapoport's `bc7892ba3999` ("vxlan: allow removal of single destination from fdb entry",
2013); the later changes around it (Roopa Prabhu `3ad7a4b141eb`, 2017; Ido Schimmel `ebe642067455`, 2025) kept
it. That is 13 years of the same answer, and on 2026-12-25 Ido closed our K3a vxlan RFC with "do nothing unless a
real user". A user can reach this with plain commands (a remote added with a `port`, deleted with `dst` only), so
it is not analyzer-only; but I have no report of anyone hitting it. If it is ever sent, it is a one-paragraph
question to the vxlan maintainers, not a patch. Lines blamed on net-next `52ea7895c537`.
