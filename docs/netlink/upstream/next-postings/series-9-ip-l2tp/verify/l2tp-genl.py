#!/usr/bin/env python3
# l2tp-genl.py timeout TUNNEL SESSION MSECS : SESSION_MODIFY, set the reorder timeout (ip cannot set it)
# l2tp-genl.py ppp TUNNEL SESSION           : SESSION_CREATE of a PPP pseudowire, which has no interface name
import socket, struct, sys

def attr(t, payload):
    l = 4 + len(payload)
    return struct.pack("HH", l, t) + payload + b"\0" * (-l % 4)

def talk(s, family, cmd, attrs, version=1):
    body = struct.pack("BBH", cmd, version, 0) + attrs
    s.send(struct.pack("IHHII", 16 + len(body), family, 5, 1, 0) + body)  # REQUEST|ACK
    while True:
        d = s.recv(65536)
        l, t, f, seq, pid = struct.unpack("IHHII", d[:16])
        if t == 2:  # NLMSG_ERROR
            err = struct.unpack("i", d[16:20])[0]
            if err or family != 16:
                return err, d
            continue
        return 0, d

s = socket.socket(socket.AF_NETLINK, socket.SOCK_RAW, 16)
s.bind((0, 0))
err, d = talk(s, 16, 3, attr(2, b"l2tp\0"))  # CTRL_CMD_GETFAMILY
if err:
    sys.exit("no l2tp family: %d" % err)
p, fam = 20, None
while p < len(d):
    l, t = struct.unpack("HH", d[p:p + 4])
    if t == 1:
        fam = struct.unpack("H", d[p + 4:p + 6])[0]
    p += (l + 3) & ~3
tid, sid = int(sys.argv[2]), int(sys.argv[3])
ids = attr(9, struct.pack("I", tid)) + attr(11, struct.pack("I", sid))
if sys.argv[1] == "timeout":
    err, _ = talk(s, fam, 7, ids + attr(22, struct.pack("Q", int(sys.argv[4]))))
else:
    err, _ = talk(s, fam, 5, ids + attr(10, struct.pack("I", tid)) + attr(12, struct.pack("I", sid)) +
                  attr(1, struct.pack("H", 7)))
print("rc", err)
