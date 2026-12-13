#!/usr/bin/env python3
"""Capture what stock and patched ip send for encap xfrm, and compare the bytes.

usage: xfrm-pcap-table.py STOCK_IP PATCHED_IP CORPUS_DIR OUT_DIR

Each run is a fresh `unshare -rn` with the goip corpus's setup and an nlmon
tap made first, so d0 gets the corpus's ifindex 3. Requests are compared with
nlmsg_seq zeroed. CORPUS_DIR is xtcp2's pkg/xtcpnl/testdata/7_3_0/ws/xfrm.
"""
import os
import shlex
import shutil
import struct
import subprocess
import sys

PRE = ("ip link add d0 type dummy && ip link set d0 addrgenmode none && ip link set d0 up && "
       "ip addr add 192.0.2.10/24 dev d0 && ip -6 addr add 2001:db8:1::10/64 dev d0 nodad")
P6, P4 = "ip -6 route add 2001:db8:2::/64", "ip -4 route add 198.51.100.0/24"
GOOD6, GOOD4 = f"{P6} dev d0 encap xfrm if_id 1", f"{P4} dev d0 encap xfrm if_id 7"
FULL = f"{P4} dev d0 table 100 metric 7 scope link encap xfrm if_id 7"
MSG = "ip route add 198.51.100.0/24"  # the form the commit message quotes

# Each row has a description, the command, and what is expected of each binary:
# (rc, what the RTM_NEWROUTE/NEWNEXTHOP must equal). The target is a corpus row
# ("corpus:ec-001"), another command's capture by the same binary ("cmd:..."),
# a dictionary of required decoded fields, or None when no route request
# is expected. same_as_stock also compares the two binaries' requests.
ROWS = [
    {"description": "positive: if_id", "cmd": GOOD6,
     "stock": (0, "corpus:ec-001"), "patched": (0, "corpus:ec-001")},
    {"description": "positive: if_id link_dev", "cmd": f"{GOOD6} link_dev d0",
     "stock": (0, "corpus:ec-002"), "patched": (0, "corpus:ec-002")},
    {"description": "positive: IPv4", "cmd": GOOD4,
     "stock": (0, "corpus:ec-003"), "patched": (0, "corpus:ec-003")},
    {"description": "negative: dev after encap is dropped by stock", "cmd": f"{P6} encap xfrm if_id 1 dev d0",
     "stock": (2, "corpus:ng-001"), "patched": (0, "corpus:ec-001")},
    {"description": "negative: if_id 0", "cmd": f"{P6} dev d0 encap xfrm if_id 0",
     "stock": (255, None), "patched": (255, None)},
    {"description": "negative: no if_id", "cmd": f"{P6} dev d0 encap xfrm link_dev d0",
     "stock": (255, None), "patched": (255, None)},
    {"description": "negative: table metric scope after encap", "cmd": f"{GOOD4} table 100 metric 7 scope link",
     "stock": (0, f"cmd:{GOOD4}"), "patched": (0, f"attrs:{FULL}")},
    {"description": "negative: typo after encap", "cmd": f"{GOOD4} tabel 100",
     "stock": (0, f"cmd:{GOOD4}"), "patched": (255, None)},
    {"description": "boundary: encap last, options first", "cmd": FULL,
     "stock": (0, {"type": 24, "table": 100, "metric": 7, "scope": 253,
                   "oif": 3, "encap_type": 10, "if_id": 7}),
     "patched": (0, {"type": 24, "table": 100, "metric": 7, "scope": 253,
                     "oif": 3, "encap_type": 10, "if_id": 7}),
     "same_as_stock": True},
    {"description": "corner: multipath hop, dev and weight after encap",
     "cmd": f"{P4} nexthop encap xfrm if_id 7 dev d0 weight 5",
     "stock": (2, {"type": 24, "multipath": [
         {"oif": 0, "weight": 1, "encap_type": 10, "if_id": 7}]}),
     "patched": (0, {"type": 24, "multipath": [
         {"oif": 3, "weight": 5, "encap_type": 10, "if_id": 7}]})},
    {"description": "corner: nexthop object, dev after encap", "cmd": "ip nexthop add id 1 encap xfrm if_id 7 dev d0",
     "stock": (2, {"type": 104, "family": 0, "id": 1, "oif": None,
                   "encap_type": 10, "if_id": 7}),
     "patched": (0, {"type": 104, "family": 2, "id": 1, "oif": 3,
                     "encap_type": 10, "if_id": 7})},
    {"description": "message: no options, as IPv4 with no -4", "cmd": f"{MSG} dev d0 encap xfrm if_id 7",
     "stock": (0, "corpus:ec-003"), "patched": (0, "corpus:ec-003")},
    {"description": "message: table metric after encap", "cmd": f"{MSG} dev d0 encap xfrm if_id 7 table 100 metric 7",
     "stock": (0, f"cmd:{MSG} dev d0 encap xfrm if_id 7"), "patched": (0, f"attrs:{MSG} dev d0 table 100 metric 7 encap xfrm if_id 7")},
    {"description": "message: dev after encap", "cmd": f"{MSG} encap xfrm if_id 7 dev d0",
     "stock": (2, {"type": 24, "oif": None, "encap_type": 10, "if_id": 7}),
     "patched": (0, f"cmd:{MSG} dev d0 encap xfrm if_id 7")},
]
READ = "ip route show table all"


def script(cmd, pcap):
    return f"""
ip link add nlmon0 type nlmon && ip link set nlmon0 up && ip link set lo up && {PRE} || exit 99
tcpdump -i nlmon0 -U --immediate-mode -w {shlex.quote(pcap)} 2>{shlex.quote(pcap)}.err &
pid=$!
n=0; until grep -q listening {shlex.quote(pcap)}.err; do sleep 0.02; n=$((n+1)); [ $n -gt 200 ] && {{ echo "@@rc=98"; cat {shlex.quote(pcap)}.err; exit 98; }}; done
sleep 0.1
{cmd} 2>{shlex.quote(pcap)}.stderr
echo "@@rc=$?"
sleep 0.2
kill -INT $pid; wait $pid 2>/dev/null
{READ} | grep -v -E 'proto kernel|^(local|broadcast|multicast) '
ip nexthop show 2>/dev/null
"""


def requests(path):
    """The netlink requests in a pcap, nlmsg_seq zeroed, without the 16-byte cooked header."""
    b = open(path, "rb").read()
    assert struct.unpack_from("<I", b, 20)[0] == 253, path
    off, out = 24, []
    while off + 16 <= len(b):
        caplen = struct.unpack_from("<I", b, off + 8)[0]
        m = bytearray(b[off + 16 + 16:off + 16 + caplen])
        off += 16 + caplen
        if struct.unpack_from("<H", m, 6)[0] & 1:
            m[8:12] = bytes(4)
            out.append(bytes(m))
    return out


def attrs(buf):
    res, off = [], 0
    while off + 4 <= len(buf):
        ln, ty = struct.unpack_from("<HH", buf, off)
        res.append((ty, buf[off + 4:off + ln]))
        off += (ln + 3) & ~3
    return res


def describe(m):
    ty = struct.unpack_from("<H", m, 4)[0]
    if ty == 24:
        table, proto, scope, rtype = m[20], m[21], m[22], m[23]
        names = {1: "DST", 4: "OIF", 6: "PRIORITY", 9: "MULTIPATH", 15: "TABLE", 21: "ENCAP_TYPE", 22: "ENCAP"}
        parts = [f"{names.get(t & 0x3fff, t)}={p.hex()}" for t, p in attrs(m[28:])]
        return f"RTM_NEWROUTE len={len(m)} table={table} scope={scope} " + " ".join(parts)
    names = {16: "RTM_NEWLINK", 18: "RTM_GETLINK", 104: "RTM_NEWNEXTHOP"}
    return f"{names.get(ty, ty)} len={len(m)} {m[16:].hex()}"


def write_req(reqs):
    return [m for m in reqs if struct.unpack_from("<H", m, 4)[0] in (24, 104)]


def canon(m):
    """A RTM_NEWROUTE with its attributes sorted, for options given in another order."""
    return m[:28], sorted(attrs(m[28:]))


def attr_map(buf):
    return {ty & 0x3fff: value for ty, value in attrs(buf)}


def number(at, ty):
    return int.from_bytes(at[ty], "little") if ty in at else None


def encap_fields(at, type_attr, data_attr):
    return {"encap_type": number(at, type_attr),
            "if_id": number(attr_map(at.get(data_attr, b"")), 1)}


def fields(m):
    """Decode the fields asserted by the route and nexthop control rows."""
    ty = struct.unpack_from("<H", m, 4)[0]
    out = {"type": ty, "family": m[16]}
    if ty == 24:  # RTM_NEWROUTE
        at = attr_map(m[28:])
        out.update(table=number(at, 15) if 15 in at else m[20],
                   metric=number(at, 6), scope=m[22], oif=number(at, 4))
        out.update(encap_fields(at, 21, 22))
        if 9 in at:  # RTA_MULTIPATH
            hops, off, buf = [], 0, at[9]
            while off < len(buf):
                ln, flags, weight, oif = struct.unpack_from("<HBBi", buf, off)
                if ln < 8 or off + ln > len(buf):
                    raise ValueError("invalid rtnexthop length")
                hop = {"oif": oif, "weight": weight + 1}
                hop.update(encap_fields(attr_map(buf[off + 8:off + ln]), 21, 22))
                hops.append(hop)
                off += (ln + 3) & ~3
            out["multipath"] = hops
    elif ty == 104:  # RTM_NEWNEXTHOP
        at = attr_map(m[24:])
        out.update(id=number(at, 1), oif=number(at, 5))
        out.update(encap_fields(at, 7, 8))
    return out


def run(bindir, cmd, pcap):
    env = dict(os.environ, PATH=f"{bindir}:{os.environ['PATH']}")
    p = subprocess.run(["unshare", "-rn", "sh", "-c", script(cmd, pcap)], env=env, capture_output=True, text=True)
    out = p.stdout
    head, tail = out.split("@@rc=", 1)
    rc, dump = tail.split("\n", 1)
    err = open(pcap + ".stderr").read().strip()
    for ext in (".err", ".stderr"):
        os.unlink(pcap + ext)
    return int(rc), requests(pcap), dump.strip(), err


def main():
    stock, patched, corpus, out_dir = sys.argv[1:5]
    os.makedirs(out_dir, exist_ok=True)
    bins = {}
    for name, path in (("stock", stock), ("patched", patched)):
        d = os.path.join(out_dir, ".bin-" + name)
        os.makedirs(d, exist_ok=True)
        link = os.path.join(d, "ip")
        if os.path.lexists(link):
            os.unlink(link)
        os.symlink(os.path.abspath(path), link)
        bins[name] = d

    fails = 0
    seen = {}
    print("Byte comparisons normalize nlmsg_seq; field comparisons are labeled below.\n")
    for i, row in enumerate(ROWS, 1):
        print(f"{i:2} {row['description']}\n   {row['cmd']}")
        for name in ("stock", "patched"):
            want_rc, target = row[name]
            pcap = os.path.join(out_dir, f"{i:02}-{name}.pcap")
            rc, reqs, dump, err = run(bins[name], row["cmd"], pcap)
            w = write_req(reqs)
            seen[(name, row["cmd"])] = reqs
            ok = rc == want_rc
            why = f"rc {rc} (want {want_rc})"
            if target is None:
                ok &= not w
                why += ", no route request" if not w else ", UNEXPECTED route request"
            elif isinstance(target, dict):
                got = fields(w[0]) if len(w) == 1 else {"write_requests": len(w)}
                same = all(key in got and got[key] == value
                           for key, value in target.items())
                ok &= same
                why += f", required fields match: {same}"
                why += f"\n           fields: {got}"
                if not same:
                    why += f"\n           wanted: {target}"
            elif target.startswith("corpus:"):
                same = reqs == requests(os.path.join(corpus, target[7:], "ip.pcap"))
                ok &= same
                why += f", all requests {'identical to' if same else 'DIFFER from'} {target}"
            elif target.startswith("attrs:"):
                other = target[6:]
                if (name, other) not in seen:
                    rc2, r2, _, _ = run(bins[name], other, pcap + ".tmp")
                    os.unlink(pcap + ".tmp")
                    seen[(name, other)] = r2
                same = canon(w[0]) == canon(write_req(seen[(name, other)])[0])
                ok &= same
                why += f", same fields as `{other}`: {same}"
            elif target.startswith("cmd:"):
                other = target[4:]
                if other == row["cmd"]:
                    raise ValueError("a command cannot be its own comparison target")
                if (name, other) not in seen:
                    rc2, r2, _, _ = run(bins[name], other, pcap + ".tmp")
                    os.unlink(pcap + ".tmp")
                    seen[(name, other)] = r2
                same = reqs == seen[(name, other)]
                ok &= same
                why += f", requests identical to `{other}`: {same}"
            else:
                raise ValueError(f"unknown comparison target: {target}")
            if name == "patched" and row.get("same_as_stock"):
                same = reqs == seen[("stock", row["cmd"])]
                ok &= same
                why += f", requests identical to stock: {same}"
            fails += not ok
            print(f"   {name:7} {'ok  ' if ok else 'FAIL'} {why}")
            if err:
                print(f"           stderr: {err.splitlines()[0]}")
            for m in reqs:
                print(f"           {describe(m)}")
            for line in dump.splitlines():
                print(f"           shows: {line.strip()}")
    for d in bins.values():
        shutil.rmtree(d)
    print(f"\n{len(ROWS)} rows, {fails} checks failed")
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
