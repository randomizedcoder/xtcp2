# Kernel: an IPv4 RTM_NEWADDR for 0.0.0.0 is acked and adds nothing (AW5)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-14, in workbench breadth wave W11, by the bug-class sweep in
[iproute2-link-addr-write.md](iproute2-link-addr-write.md), where the ip side (`default`/`any` taken as an
interface address) is AW5.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

`inet_rtm_newaddr` returns 0 for an `IFA_LOCAL` of 0.0.0.0, before taking the lock. Nothing is added, no
notification is sent, and there is no extack. A caller that asked to add an address is told it worked.

## Code (v7.4-rc4)

- `inet_rtm_newaddr` (net/ipv4/devinet.c:950-1024) validates the message (`inet_validate_rtm`, :834-870, which
  requires an IFA_LOCAL to be present, :851-854). Then:

  ```c
  if (!nla_get_in_addr(tb[IFA_LOCAL]))
          return 0;
  ```

  (:964-965).
- The ioctl path has the same rule in `inet_insert_ifa` (:561-568).
- **History.** The silent 0 is older than git, in `__inet_insert_ifa`. abd0deff03d8 ("ipv4: Don't allocate ifa
  for 0.0.0.0 in inet_rtm_newaddr()", 2024-10-21) moved it earlier without changing what the caller sees. Its
  message describes it as the existing behaviour, so this is probably kept on purpose (SIOCSIFADDR with 0.0.0.0
  is the old way to clear an address). Over netlink it is still a silent no-op.

## Seen live

Row `linkaddrx/aw5-default` (pkg/xtcpnl/testdata/7_3_1/ws/linkaddrx/), on the `d0` dummy:

```
ip -4 addr add default dev d0
```

- **Sent:** `addr 2/0 f=0x0 s=0 2=00000000 1=00000000`, IFA_LOCAL and IFA_ADDRESS both 0.0.0.0, prefix length 0
  (TestWsLinkaddrxCorpus).
- **Result:** rc 0, no output.
- **Readback** (`ip -d address show dev d0`): no `inet` line.

Without `-4` (`aw5-any`), ip sends AF_UNSPEC, and the kernel refuses that with EOPNOTSUPP, so the silent case
needs an explicit family.

## Expected vs actual

- **Expected:** EINVAL with an extack such as "ipv4: Local address is unspecified", as IPv6 refuses `::`
  (`ipv6_add_addr`'s address-type check, net/ipv6/addrconf.c:1087).
- **Actual:** 0, and nothing is added.

## Status

Lead. The behaviour is long-standing and was recently kept on purpose, so a fix would at most add an extack
warning. It is recorded because a netlink client cannot tell this no-op from a successful add.

## Possible fixes (kernel side, not proposed upstream)

1. Return -EINVAL with an extack for RTM_NEWADDR, leaving the ioctl path as it is.
2. Or keep the 0 and set an extack warning, which iproute2 prints.
