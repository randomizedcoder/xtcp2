import struct, sys
sys.path.insert(0, sys.argv[1])
from nl import *
d = sys.argv[2]
# struct tc_fq_codel_xstats: type=TCA_FQ_CODEL_XSTATS_CLASS(1), then class_stats {s32 deficit, u32 ldelay, count, lastcount, dropping, s32 drop_next}
for n, v in (('min', -2**31), ('neg', -5000), ('pos', 5000)):
    cl = struct.pack('IiIIIIi', 1, 100, 2000, 3, 2, 1, v)
    cl += b'\0' * (40 - len(cl))
    write(d + '/fqcodel-%s.bin' % n, qdisc('fq_codel', b'', stats2_app(cl)))
