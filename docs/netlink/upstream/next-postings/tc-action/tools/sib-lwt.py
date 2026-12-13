import sys; sys.path.insert(0, sys.argv[1]); from nl import *
o = sys.argv[2]
RTM_NEWROUTE = 24
def route(*opts):
    rtm = struct.pack('BBBBBBBBI', 2, 32, 0, 0, 254, 3, 0, 1, 0)   # AF_INET /32 main boot universe unicast
    enc = nest(22, attr(2, bytes([10, 0, 0, 2])), nest(8, *opts))
    return msg(RTM_NEWROUTE, rtm + attr(1, bytes([10, 9, 9, 9])) + attr(21, u16(2)) + enc)
def gen(cls, typ, data): return attr(1, be16(cls)) + attr(2, u8(typ)) + attr(3, data)
out(o + '/sib-lwt-geneve-ok.bin', route(nest(1, gen(0x0102, 0x80, bytes.fromhex('11223344')))))
out(o + '/sib-lwt-geneve-notype.bin', route(nest(1, attr(1, be16(0x0102)) + attr(3, bytes.fromhex('11223344')))))
out(o + '/sib-lwt-geneve-odd.bin', route(nest(1, gen(0x0102, 0x80, bytes.fromhex('112233')) + gen(0x0103, 0x81, bytes.fromhex('55667788')))))
out(o + '/sib-lwt-vxlan-nogbp.bin', route(nest(2)))
out(o + '/sib-lwt-erspan-nover.bin', route(nest(3, attr(2, be32(12)))))
out(o + '/sib-lwt-erspan1-noindex.bin', route(nest(3, attr(1, u8(1)))))
out(o + '/sib-lwt-erspan2-nohwid.bin', route(nest(3, attr(1, u8(2)), attr(3, u8(1)))))
