#!/usr/bin/env python3
"""Compare the RTM_NEWROUTE/RTM_NEWNEXTHOP bytes an x86 and an s390x ip send.

usage: be-compare.py X86_IP S390X_IP X86_SO S390X_SO
Rows come from lwt-table.py. Each row runs in `unshare -rn`, with an
LD_PRELOAD shim dumping each sendmsg. Headers are decoded in each build's
byte order; a leaf matches when its bytes are equal or, for 2/4/8-byte
leaves, its integer value is equal (a host-order int).
"""
import os
import struct
import subprocess
import sys
import tempfile

here = os.path.dirname(os.path.abspath(__file__))
src = open(os.path.join(here, "lwt-table.py")).read()
ns = {}
exec(src.split("def short")[0], ns)
ROWS = ns["ROWS"]

RTM_NEWROUTE, RTM_NEWNEXTHOP = 24, 104
FAMHDR = {RTM_NEWROUTE: 12, RTM_NEWNEXTHOP: 8}
ENCAP = {RTM_NEWROUTE: 22, RTM_NEWNEXTHOP: 8}
ENCAP_TYPE = {RTM_NEWROUTE: 21, RTM_NEWNEXTHOP: 7}
LWT_SEG6, SEG6_IPTUNNEL_SRH = 5, 1


def attrs(buf, e, depth=0):
    out, off = [], 0
    while off + 4 <= len(buf):
        ln, ty = struct.unpack_from(e + "HH", buf, off)
        if ln < 4 or off + ln > len(buf):
            return None
        out.append((ty & 0x3fff, bytes(buf[off + 4:off + ln])))
        off += (ln + 3) & ~3
    return out if off >= len(buf) else None


def tree(buf, e, nested):
    res = []
    for ty, pay in attrs(buf, e) or []:
        sub = attrs(pay, e) if nested and len(pay) >= 4 else None
        res.append((ty, tree(pay, e, True) if sub else pay))
    return res


def decode(hexline, e):
    b = bytes.fromhex(hexline)
    _, ty, flags = struct.unpack_from(e + "IHH", b, 0)
    if ty not in FAMHDR:
        return None
    fam = b[16:16 + FAMHDR[ty]]
    top = []
    for aty, pay in attrs(b[16 + FAMHDR[ty]:], e) or []:
        top.append((aty, tree(pay, e, False) if aty == ENCAP[ty] else pay))
    return ty, flags, fam, top


def leaf_eq(a, b, ctx):
    if a == b:
        return True
    if len(a) == len(b) and len(a) in (2, 4, 8):
        f = {2: "H", 4: "I", 8: "Q"}[len(a)]
        if struct.unpack("<" + f, a) == struct.unpack(">" + f, b):
            return True
    na, nb = attrs(a, "<"), attrs(b, ">")
    if na and nb and len(a) >= 4:
        out = []
        diff(tree(a, "<", True), tree(b, ">", True), "", "", out)
        return not out
    if ctx == "seg6srh" and len(a) == len(b) >= 4:
        return a[:4] == b[3::-1] and a[4:] == b[4:]
    return False


def diff(a, b, path, ctx, out):
    if isinstance(a, list) != isinstance(b, list):
        out.append(f"{path}: nested vs leaf")
        return
    if not isinstance(a, list):
        if not leaf_eq(a, b, ctx):
            out.append(f"{path}: {a.hex()} vs {b.hex()}")
        return
    if [t for t, _ in a] != [t for t, _ in b]:
        out.append(f"{path}: types {[t for t, _ in a]} vs {[t for t, _ in b]}")
        return
    for (t, x), (_, y) in zip(a, b):
        c = "seg6srh" if ctx == "seg6" and t == SEG6_IPTUNNEL_SRH else ctx
        diff(x, y, f"{path}/{t}", c, out)


def capture(ip, so, cmd, s390x):
    cmd = cmd.removeprefix("VALGRIND ")
    with tempfile.NamedTemporaryFile("r", suffix=".nl") as f:
        if s390x:
            run = f"qemu-s390x -E LD_PRELOAD={so} -E NLDUMP={f.name} {ip}"
        else:
            run = f"LD_PRELOAD={so} NLDUMP={f.name} {ip}"
        base = f"qemu-s390x {ip}" if s390x else ip
        script = f"{base} link set lo up; " \
                 f"{cmd.replace('ip ', run + ' ', 1)} >/dev/null 2>&1; echo $?"
        p = subprocess.run(["unshare", "-rn", "sh", "-c", script],
                           capture_output=True, text=True)
        lines = [l.strip() for l in f.read().splitlines() if l.strip()]
    e = ">" if s390x else "<"
    msgs = [m for m in (decode(l, e) for l in lines) if m]
    return p.stdout.strip(), msgs


def main():
    x86, s390x, so86, so390 = sys.argv[1:5]
    for rid, desc, exp, cmd, _ in ROWS:
        rc1, m1 = capture(x86, so86, cmd, False)
        rc2, m2 = capture(s390x, so390, cmd, True)
        out = []
        if len(m1) != len(m2):
            out.append(f"{len(m1)} vs {len(m2)} requests")
        for a, b in zip(m1, m2):
            if a[:3] != b[:3] and (a[0], a[2]) != (b[0], b[2]):
                out.append("header differs")
            enc = [p for t, p in a[3] if t == ENCAP_TYPE[a[0]]]
            ctx = "seg6" if enc and struct.unpack("<H", enc[0])[0] == LWT_SEG6 else ""
            diff(a[3], b[3], "", ctx, out)
        status = "SAME" if not out else "DIFF " + "; ".join(out)
        n = len(m1)
        print(f"{rid:5} x86 rc {rc1:3}  s390x rc {rc2:3}  sent {n}  {status}")


main()
