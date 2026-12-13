#!/usr/bin/env python3
"""Run the lwtunnel encap test table against one or more ip binaries.

usage: lwt-table.py NAME=/path/to/ip [NAME=/path/to/ip ...]
Each row runs in a fresh `unshare -rn` namespace with lo up.
"""
import os
import re
import subprocess
import sys


def addrs(n, short=False):
    if short:
        return ",".join(f"::{i:x}" for i in range(1, n + 1))
    return ",".join(f"2001:db8:9::{i:x}" for i in range(1, n + 1))


SEG1024 = "2001:0db8:0000:0000:0000:0000:0000:0001," * 25 + "2001:db8::1234:5678:9abc"
assert len(SEG1024) == 1024
COLONS128 = ",".join(["::"] * 128)
R6 = "ip -6 route show table all"
NH = "ip nexthop show"

# (id, description, expected-after-fix, command, show command)
ROWS = [
    ("p1", "positive: seg6 encap, one segment", "rc 0, installed",
     "ip -6 route add 2001:db8:1::/64 encap seg6 mode encap segs 2001:db8:9::1 dev lo", R6),
    ("p2", "positive: seg6 hmac 5", "rc 0, hmac 5",
     "ip -6 route add 2001:db8:1::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac 5 dev lo", R6),
    ("p3", "positive: next-csid lblen 32 nflen 16 last", "rc 0",
     "ip -6 route add 2001:db8:2::/64 dev lo encap seg6local action End flavors next-csid lblen 32 nflen 16", R6),
    ("p4", "positive: next-csid then dev lo", "rc 0",
     "ip -6 route add 2001:db8:2::/64 encap seg6local action End flavors next-csid dev lo", R6),
    ("p5", "positive: xfrm after dev, table 100, metric 7", "rc 0, table 100 metric 7",
     "ip route add 198.51.100.0/24 dev lo table 100 metric 7 encap xfrm if_id 1", "ip route show table all"),
    ("p6", "positive: a route at 59 segments", "rc 0, segs 59",
     f"ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs {addrs(59)} dev lo", R6),
    ("p7", "positive: a nexthop at 60 segments", "rc 0, segs 60",
     f"ip nexthop add id 1 encap seg6 mode encap segs {addrs(60)} dev lo", NH),
    ("p8", "positive: ioam6 trace then dev lo", "same as stock",
     "ip -6 route add 2001:db8:5::/64 encap ioam6 trace prealloc type 0x800000 ns 1 size 12 dev lo", R6),
    ("p9", "positive: seg6local srh segs then dev lo", "rc 0",
     "ip -6 route add 2001:db8:6::/64 encap seg6local action End.B6 srh segs 2001:db8:9::1 dev lo", R6),
    ("b1a", "corner: next-csid last (1)", "rc 0, no crash",
     "ip -6 route add 2001:db8:2::/64 dev lo encap seg6local action End flavors next-csid", R6),
    ("b1b", "corner: next-csid lblen 32 last (1)", "rc 0, no crash",
     "ip -6 route add 2001:db8:2::/64 dev lo encap seg6local action End flavors next-csid lblen 32", R6),
    ("b2a", "negative: xfrm if_id 1 table 100 metric 7 (2)", "table 100 metric 7",
     "ip route add 198.51.100.0/24 dev lo encap xfrm if_id 1 table 100 metric 7", "ip route show table all"),
    ("b2b", "negative: xfrm if_id 1 dev lo (2)", "rc 0, dev lo",
     "ip route add 198.51.100.0/24 encap xfrm if_id 1 dev lo", "ip route show table all"),
    ("b3", "negative: hmac x (3)", "refused",
     "ip -6 route add 2001:db8:3::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac x dev lo", R6),
    ("b4", "boundary: segs of 1024 bytes (4)", "refused",
     f"ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs {SEG1024} dev lo", R6),
    ("b9a", "boundary: a route at 60 segments (9)", "rc 1, nothing installed",
     f"ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs {addrs(60)} dev lo", R6),
    ("b9b", "boundary: a nexthop at 61 segments (9)", "rc 1, nothing installed",
     f"ip nexthop add id 1 encap seg6 mode encap segs {addrs(61)} dev lo", NH),
    ("b9c", "boundary: a route at 63 short segments (9)", "rc 1, rta_addattr_l error",
     f"ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs {addrs(63, True)} dev lo", R6),
    ("b9d", "boundary: a nexthop at 63 short segments (9)", "rc 1, rta_addattr_l error",
     f"ip nexthop add id 1 encap seg6 mode encap segs {addrs(63, True)} dev lo", NH),
    ("b6a", "boundary: seg6, 128 :: (6)", "rc 1, Too many segments",
     f"ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs {COLONS128} dev lo", R6),
    ("b6b", "boundary: rpl, 128 :: (6)", "rc 1, Too many segments",
     f"ip -6 route add 2001:db8:4::/64 encap rpl segs {COLONS128} dev lo", R6),
    ("b6c", "boundary: seg6local End.B6.Encaps, 128 :: (6, new)", "rc 1, no crash",
     f"ip -6 route add 2001:db8:4::/64 encap seg6local action End.B6.Encaps srh segs {COLONS128} dev lo", R6),
    ("b7", "negative: encap seg6 dev lo (7)", "mode is required",
     "ip -6 route add 2001:db8:2::/64 encap seg6 dev lo", R6),
    ("b7b", "positive: mode encap, no segs (7, new)", "rc 0, as stock",
     "ip -6 route add 2001:db8:2::/64 encap seg6 mode encap dev lo", R6),
    ("b8a", "corner: ioam6 trace last (8)", "sent (kernel may lack ioam6)",
     "ip -6 route add 2001:db8:5::/64 dev lo encap ioam6 trace prealloc type 0x800000 ns 1 size 12", R6),
    ("b8b", "corner: srh segs S last (8)", "rc 0",
     "ip -6 route add 2001:db8:6::/64 dev lo encap seg6local action End.B6 srh segs 2001:db8:9::1", R6),
    ("b5", "corner: encap ila 1:2 under valgrind (5)", "0 from get_addr64",
     "VALGRIND ip -6 route add 2001:db8:7::/64 encap ila 1:2 csum-mode no-action dev lo", R6),
    ("b5b", "positive: encap ila 1:2:3:4 under valgrind", "0 from get_addr64",
     "VALGRIND ip -6 route add 2001:db8:7::/64 encap ila 1:2:3:4 csum-mode no-action dev lo", R6),
]


def short(text):
    text = re.sub(r"\[[^]]*\]", "[..]", text)
    return text.strip().splitlines()[0][:90] if text.strip() else ""


def run(ip, cmd, show):
    valgrind = cmd.startswith("VALGRIND ")
    if valgrind:
        cmd = cmd[len("VALGRIND "):]
    cmd = cmd.replace("ip ", ip + " ", 1)
    if valgrind:
        cmd = "valgrind -q --track-origins=yes " + cmd
    show = show.replace("ip ", ip + " ", 1)
    script = f"{ip} link set lo up; {cmd}; echo \"@@rc=$?\" >&2; {show} 2>/dev/null"
    p = subprocess.run(os.environ.get("UNSHARE", "unshare -rn").split() + ["sh", "-c", script],
                       capture_output=True, text=True)
    err = p.stderr
    m = re.search(r"@@rc=(\d+)", err)
    rc = m.group(1) if m else "?"
    err = err.split("@@rc=")[0]
    if valgrind:
        origins = re.findall(r"by a stack allocation\n(?:==\d+==)?\s+at 0x[0-9A-F]+: (\w+)", err)
        tot = err.count("points to uninitialised")
        return f"rc {rc}, uninit {tot} (origins: {', '.join(origins) or '-'})"
    msg = short(err)
    out = short(p.stdout)
    return f"rc {rc}" + (f", err: {msg}" if msg else "") + (f", shows: {out}" if out else "")


def main():
    bins = [a.split("=", 1) for a in sys.argv[1:]]
    for rid, desc, exp, cmd, show in ROWS:
        print(f"{rid} | {desc} | expect: {exp}")
        for name, ip in bins:
            print(f"    {name:6} {run(ip, cmd, show)}")


main()
