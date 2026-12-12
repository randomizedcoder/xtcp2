#!/usr/bin/env python3
"""What issue 9 does to kernel state. usage: replace-table.py NAME=/path/ip ..."""
import re, subprocess, sys
def a(n, short=False):
    return ",".join((f"::{i:x}" if short else f"2001:db8:9::{i:x}") for i in range(1, n + 1))
P = "2001:db8:4::/64"
ONE = f"encap seg6 mode encap segs 2001:db8:9::1"
R = "IP -6 route show " + P
N = "IP nexthop show id 1"
ROWS = [
 ("r1","positive: route replace, 59 segs","encap updated, rc 0",f"IP -6 route add {P} {ONE} dev lo",f"IP -6 route replace {P} encap seg6 mode encap segs {a(59)} dev lo",R),
 ("r2","boundary: route add, 60 segs","rc 1, no route","true",f"IP -6 route add {P} encap seg6 mode encap segs {a(60)} dev lo",R),
 ("r3","negative: route replace of an encap route, 60 segs","rc 1, old encap kept",f"IP -6 route add {P} {ONE} dev lo",f"IP -6 route replace {P} encap seg6 mode encap segs {a(60)} dev lo",R),
 ("r4","negative: route change of an encap route, 60 segs","rc 1, old encap kept",f"IP -6 route add {P} {ONE} dev lo",f"IP -6 route change {P} encap seg6 mode encap segs {a(60)} dev lo",R),
 ("r5","boundary: route replace, 63 short segs","rc 1, old encap kept",f"IP -6 route add {P} {ONE} dev lo",f"IP -6 route replace {P} encap seg6 mode encap segs {a(63,True)} dev lo",R),
 ("n1","positive: nexthop replace, 60 segs","encap updated, rc 0",f"IP nexthop add id 1 {ONE} dev lo",f"IP nexthop replace id 1 encap seg6 mode encap segs {a(60)} dev lo",N),
 ("n2","negative: nexthop replace of an encap nexthop, 61 segs","rc 1, old encap kept",f"IP nexthop add id 1 {ONE} dev lo",f"IP nexthop replace id 1 encap seg6 mode encap segs {a(61)} dev lo",N),
 ("x1","comparison: encap xfrm if_id 1 table 100 metric 7 (issue 2)","stock: wrong table","true","IP route add 198.51.100.0/24 dev lo encap xfrm if_id 1 table 100 metric 7","IP route show table all 198.51.100.0/24"),
]
def short(t):
    t = re.sub(r"segs (\d+) \[[^]]*\]", r"segs \1", t.strip())
    return t.splitlines()[0][:80] if t else "(none)"
for rid, d, e, pre, cmd, show in ROWS:
    print(f"{rid} | {d} | expect: {e}")
    for spec in sys.argv[1:]:
        n, ip = spec.split("=", 1)
        s = f"{ip} link set lo up; {pre.replace('IP', ip)}; {cmd.replace('IP', ip)} 2>/tmp/e$$; echo \"rc=$?\"; head -1 /tmp/e$$ | cut -c1-60; rm -f /tmp/e$$; echo @@; {show.replace('IP', ip)}"
        o = subprocess.run(["unshare","-rn","sh","-c",s],capture_output=True,text=True).stdout
        h, _, st = o.partition("@@")
        print(f"    {n:6} {' '.join(h.split())} => {short(st)}")
