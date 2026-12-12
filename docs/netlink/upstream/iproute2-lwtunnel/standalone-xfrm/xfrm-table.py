#!/usr/bin/env python3
"""encap xfrm argument handling. usage: xfrm-table.py NAME=/path/ip ..."""
import subprocess, sys
P = "198.51.100.0/24"
ALL = "IP route show table all " + P
ROWS = [
 ("positive: dev, then encap last", "rc 0, dev lo", f"IP route add {P} dev lo encap xfrm if_id 1"),
 ("positive: options before encap", "rc 0, table 100 metric 7", f"IP route add {P} dev lo table 100 metric 7 encap xfrm if_id 1"),
 ("positive: if_id and link_dev, then table", "rc 0, table 100", f"IP route add {P} dev lo encap xfrm if_id 1 link_dev lo table 100"),
 ("positive: link_dev before if_id", "rc 0", f"IP route add {P} dev lo encap xfrm link_dev lo if_id 1"),
 ("negative: table and metric after encap", "rc 0, table 100 metric 7", f"IP route add {P} dev lo encap xfrm if_id 1 table 100 metric 7"),
 ("negative: dev after encap", "rc 0, dev lo", f"IP route add {P} encap xfrm if_id 1 dev lo"),
 ("negative: metric after encap", "rc 0, metric 7", f"IP route add {P} dev lo encap xfrm if_id 1 metric 7"),
 ("negative: scope after encap", "rc 0, scope host", f"IP route add {P} dev lo encap xfrm if_id 1 scope host"),
 ("negative: typo after encap", "error, not ignored", f"IP route add {P} dev lo encap xfrm if_id 1 tabel 100"),
 ("negative: no if_id", "error", f"IP route add {P} dev lo encap xfrm"),
 ("negative: if_id with no value", "error", f"IP route add {P} dev lo encap xfrm if_id"),
 ("negative: duplicate if_id", "error", f"IP route add {P} dev lo encap xfrm if_id 1 if_id 2"),
 ("corner: option first, no if_id", "error", f"IP route add {P} dev lo encap xfrm table 100"),
 ("positive: hop in multipath, then metric", "rc 0, metric 7", f"IP route add {P} metric 7 nexthop dev lo encap xfrm if_id 1"),
 ("negative: multipath hop, weight after encap", "rc 0, weight 5", f"IP route add {P} nexthop encap xfrm if_id 1 dev lo weight 5"),
 ("negative: nexthop object, dev after encap", "rc 0, dev lo", "IP nexthop add id 1 encap xfrm if_id 1 dev lo"),
]
for d, e, cmd in ROWS:
    print(f"{d} | expect: {e}")
    show = "IP nexthop show" if "nexthop add" in cmd else ALL
    for spec in sys.argv[1:]:
        n, ip = spec.split("=", 1)
        s = f"{ip} link set lo up; {cmd.replace('IP', ip)} 2>/tmp/e$$; echo \"rc=$?\"; head -1 /tmp/e$$ | cut -c1-58; rm -f /tmp/e$$; echo @@; {show.replace('IP', ip)} 2>/dev/null"
        o = subprocess.run(["unshare","-rn","sh","-c",s],capture_output=True,text=True).stdout
        h, _, st = o.partition("@@")
        st = " ".join(st.split())[:82] or "(none)"
        print(f"    {n:6} {' '.join(h.split())} => {st}")
