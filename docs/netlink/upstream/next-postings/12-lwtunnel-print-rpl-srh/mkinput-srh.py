import os, struct, sys
RTM_NEWROUTE = 24
RTA_DST, RTA_OIF, RTA_ENCAP_TYPE, RTA_ENCAP = 1, 4, 21, 22
SEG6, RPL, SEG6LOCAL = 5, 8, 7
BUF = 16384
def attr(typ, val):
    a = struct.pack("<HH", 4 + len(val), typ) + val
    return a + b"\0" * (-len(a) % 4)
def msg(typ, hdr, attrs):
    body = hdr + attrs
    return struct.pack("<IHHII", 16 + len(body), typ, 0, 0, 0) + body
def route(etype, encap, pad=0):
    rtm = struct.pack("<BBBBBBBBI", 10, 64, 0, 0, 254, 3, 0, 1, 0)
    attrs = attr(RTA_DST, bytes.fromhex("20010db8000200000000000000000000"))
    attrs += attr(RTA_OIF, struct.pack("<I", 1))
    if pad:
        attrs += attr(0x7ff0, b"\x41" * pad)
    attrs += attr(RTA_ENCAP_TYPE, struct.pack("<H", etype))
    attrs += attr(RTA_ENCAP, encap)
    return msg(RTM_NEWROUTE, rtm, attrs)
A1 = bytes.fromhex("20010db8000000000000000000000001")
A2 = bytes.fromhex("20010db8000000000000000000000002")
def srh(hdrlen, first, flags, body=b""):
    return struct.pack("<BBBBBBH", 0, hdrlen, 4, first, first, flags, 0) + body
def seg6(s): return attr(1, struct.pack("<i", 1) + s)            # SEG6_IPTUNNEL_SRH, mode encap
def seg6local(s): return attr(1, struct.pack("<I", 1)) + attr(2, s)  # ACTION End, SRH
hm = struct.pack(">BBHI", 5, 38, 0, 0x1234) + b"\0" * 32
cases = {
  "seg6-ok":        lambda pad: route(SEG6, seg6(srh(4, 1, 0, A1 + A2)), pad),
  "seg6-ok-hmac":   lambda pad: route(SEG6, seg6(srh(9, 1, 8, A1 + A2 + hm)), pad),
  "seg6-short":     lambda pad: route(SEG6, seg6(srh(0, 255, 0)), pad),
  "seg6-hmac":      lambda pad: route(SEG6, seg6(srh(255, 0, 8, A1)), pad),
  "seg6-hmac-under":lambda pad: route(SEG6, seg6(srh(0, 0, 8, A1)), pad),
  "seg6-tiny":      lambda pad: route(SEG6, attr(1, b"\x01\0"), pad),
  "seg6local-ok":   lambda pad: route(SEG6LOCAL, seg6local(srh(4, 1, 0, A1 + A2)), pad),
  "seg6local-short":lambda pad: route(SEG6LOCAL, seg6local(srh(0, 255, 0)), pad),
  "rpl-ok":         lambda pad: route(RPL, attr(1, struct.pack("<BBBBI", 0, 2, 3, 1, 0) + A1), pad),
  "rpl-short":      lambda pad: route(RPL, attr(1, struct.pack("<BBBBI", 0, 0, 3, 255, 0)), pad),
}
out = sys.argv[1]
for name, f in cases.items():
    m = f(0)
    open(f"{out}/{name}.bin", "wb").write(m)
    if "ok" not in name:
        m2 = f(BUF - len(m) - 4)
        assert len(m2) == BUF, len(m2)
        open(f"{out}/{name}-end.bin", "wb").write(m2)
