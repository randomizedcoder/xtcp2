# tc-sched-craft.py OUTDIR : write crafted RTM_NEWQDISC record files for `tc monitor file`
import struct, sys, os
out = sys.argv[1]
def al(n): return (n + 3) & ~3
def attr(t, payload, pad=True, length=None):
    l = 4 + len(payload) if length is None else length
    b = struct.pack("HH", l, t) + payload
    return b + b"\0" * (al(len(b)) - len(b)) if pad else b
def msg(kind, opts, mtype=36, extra=b""):
    body = struct.pack("BBHiIII", 0, 0, 0, 1, 0x10000, 0xffffffff, 0)
    body += attr(1, kind.encode() + b"\0") + opts + extra
    return struct.pack("IHHII", 16 + len(body), mtype, 0, 0, 0) + body
def qopt(num_tc, hw=1, count=None, offset=None):
    count = count or [1] * 16; offset = offset or list(range(16))
    b = struct.pack("B16sB", num_tc, bytes([0] * 16), hw) + struct.pack("16H", *count) + struct.pack("16H", *offset)
    return b + b"\0" * (al(len(b)) - len(b))
def rates(t, n, v=1000): return attr(t, b"".join(attr(t, struct.pack("Q", v + i)) for i in range(n)))
def w(name, data): open(os.path.join(out, name), "wb").write(data)
NEST = 0x8000
# Q53: 40 min_rate members, 40 max_rate members
w("q53-min", msg("mqprio", attr(2, qopt(2) + rates(3, 40))))
w("q53-max", msg("mqprio", attr(2, qopt(2) + rates(4, 40))))
w("q53-ok", msg("mqprio", attr(2, qopt(2) + rates(3, 2) + rates(4, 2))))
w("q53-16", msg("mqprio", attr(2, qopt(16) + rates(3, 16) + rates(4, 16))))
# Q54 mqprio: empty MODE/SHAPER; num_tc 17 with rates; num_tc 200
w("q54-mode0", msg("mqprio", attr(2, qopt(2) + attr(1, b"") + attr(2, b"") + struct.pack("HHHH", 4, 9, 1, 1))))
w("q54-tc17", msg("mqprio", attr(2, qopt(17) + rates(3, 2))))
w("q54-tc200", msg("mqprio", attr(2, qopt(200))))
w("q54-modeok", msg("mqprio", attr(2, qopt(2) + attr(1, struct.pack("H", 1)) + attr(2, struct.pack("H", 1)))))
# Q65: explicit mode dcb, shaper dcb
w("q65-dcb", msg("mqprio", attr(2, qopt(2) + attr(1, struct.pack("H", 0)) + attr(2, struct.pack("H", 0)))))
w("q65-sw", msg("mqprio", attr(2, qopt(2, hw=0) + attr(5 | NEST, attr(1, struct.pack("I", 0)) + attr(2, struct.pack("I", 1))))))
w("q65-hw", msg("mqprio", attr(2, qopt(2, hw=1) + attr(5 | NEST, attr(1, struct.pack("I", 0)) + attr(2, struct.pack("I", 1))))))
# Q54 taprio: short PRIOMAP (4 bytes), num_tc 200
w("q54-taprio-short", msg("taprio", attr(2, attr(1, b"\x02\0\0\0") + attr(5, struct.pack("i", 11)))))
w("q54-taprio-tc200", msg("taprio", attr(2, attr(1, qopt(200)))))
w("q54-taprio-ok", msg("taprio", attr(2, attr(1, qopt(2)))))
# Q59: negative base-time; Q55: txtime delay 0x80000000
w("q59", msg("taprio", attr(2, attr(1, qopt(2)) + attr(3, struct.pack("q", -5)) + attr(8, struct.pack("q", -6)) + attr(9, struct.pack("q", -7)))))
w("q55", msg("taprio", attr(2, attr(1, qopt(2)) + attr(11, struct.pack("I", 0x80000000)))))
# Q62: etf delta -5
w("q62", msg("etf", attr(2, attr(1, struct.pack("iiI", -5, 11, 0)))))
# ets: Q47 list ending in a foreign attribute; Q64 foreign attribute between bands; canonical
def ets(q, p): return attr(2, attr(1, b"\x03") + attr(3 | NEST, q) + attr(5 | NEST, p))
qb = lambda v: attr(4, struct.pack("I", v))
pb = lambda v: attr(6, struct.pack("B", v))
fo = attr(9, struct.pack("I", 7))
w("ets-ok", msg("ets", ets(qb(1500) + qb(3000), b"".join(pb(i % 3) for i in range(16)))))
w("q47-quanta", msg("ets", ets(qb(1500) + fo, pb(0) + pb(1))))
w("q47-priomap", msg("ets", ets(qb(1500), pb(0) + attr(9, b"\x07"))))
w("q64-foreign", msg("ets", ets(qb(1500) + fo + qb(3000), pb(0) + attr(9, b"\x07") + pb(2))))
w("q64-len4", msg("ets", ets(qb(1500) + qb(3000), attr(6, struct.pack("I", 1)) + pb(2))))
w("q64-len8", msg("ets", ets(attr(4, struct.pack("II", 1500, 9)) + qb(3000), pb(0) + pb(2))))
# Q54: a second message whose empty MODE is its last attribute reads the first message's bytes
a = msg("mqprio", attr(2, qopt(2) + attr(9, b"\0" * 8) + attr(1, struct.pack("H", 1))))
b = msg("mqprio", attr(2, qopt(2) + attr(9, b"\0" * 4) + attr(2, b"") + attr(1, b"")))
w("q54-stale", a + b)
w("q54-stale-b", b)
w("q65-mix", msg("mqprio", attr(2, qopt(2) + attr(1, struct.pack("H", 0)) + attr(2, struct.pack("H", 1)))))
w("q65-unk", msg("mqprio", attr(2, qopt(2) + attr(1, struct.pack("H", 7)) + attr(2, struct.pack("H", 7)))))
# Q62 (widened 2026-11-28): fq TCA_FQ_WEIGHTS (17) with a negative weight, and a sane one
w("fq-neg", msg("fq", attr(2, attr(17, struct.pack("iii", -5, 1000, 2000)))))
w("fq-ok", msg("fq", attr(2, attr(17, struct.pack("iii", 589824, 196608, 65536)))))
