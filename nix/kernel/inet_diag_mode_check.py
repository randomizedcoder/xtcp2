#!/usr/bin/env python3
"""Guest checks the in-tree selftest cannot make: kernels without the feature,
without its sysctl, or without network namespaces. Raw netlink, no imports
from the kernel tree."""
import errno
import os
import socket
import struct
import sys

LOCAL, GLOBAL, COOKIE = 20, 22, 23
SYSCTL = "/proc/sys/net/core/sock_diag_all_netns"


def dump(command, family=socket.AF_INET):
    """Return the records of one TCP dump as (attribute types, body)."""
    rows = []
    with socket.socket(socket.AF_NETLINK, socket.SOCK_RAW, 4) as sk:
        sk.settimeout(10)
        req = struct.pack("=BBBBI", family, 6, 2, 0, 0xFFFFFFFF)
        req += bytes(40) + b"\xff" * 8
        sk.send(struct.pack("=IHHII", 16 + len(req), command, 0x301, 1, 0) + req)
        while True:
            data = sk.recv(1 << 20)
            pos = 0
            while pos < len(data):
                size, kind = struct.unpack_from("=IH", data, pos)
                body = data[pos + 16 : pos + size]
                pos += (size + 3) & ~3
                if kind == 2:
                    err = struct.unpack_from("=i", body)[0]
                    if err:
                        raise OSError(-err, os.strerror(-err))
                elif kind == 3:
                    return rows
                else:
                    attrs, at = set(), 72
                    while at < len(body):
                        alen, atype = struct.unpack_from("=HH", body, at)
                        attrs.add(atype & 0x3FFF)
                        at += (alen + 3) & ~3
                    rows.append((attrs, body))


def dump_errno(command):
    try:
        dump(command)
    except OSError as error:
        return error.errno
    return 0


def global_errno():
    return dump_errno(GLOBAL)


def expect(description, got, expected):
    if got != expected:
        raise SystemExit(f"FAIL {description}: got {got!r}, expected {expected!r}")
    print(f"ok {description}")


def main():
    mode = sys.argv[1]
    for family in (socket.AF_INET, socket.AF_INET6):
        rows = dump(LOCAL, family)
        expect(f"local dump family {family} has no netns cookie",
               any(COOKIE in attrs for attrs, _ in rows), False)
    if mode == "control":
        expect("sysctl absent", os.path.exists(SYSCTL), False)
        expect("unpatched kernel rejects the command", global_errno(), errno.EINVAL)
    elif mode == "no-sysctl":
        expect("sysctl absent", os.path.exists(SYSCTL), False)
        expect("no sysctl means disabled", global_errno(), errno.EACCES)
    elif mode == "nonetns":
        expect("disabled by default", global_errno(), errno.EACCES)
        with open(SYSCTL, "w", encoding="ascii") as out:
            out.write("1")
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.bind(("127.0.0.1", 0))
        listener.listen(8)
        client = socket.create_connection(listener.getsockname())
        server, _ = listener.accept()
        want = sorted(body[:2] + body[4:52] for _, body in dump(LOCAL))
        rows = dump(GLOBAL)
        expect("three sockets", len(want), 3)
        expect("global equals local without namespaces",
               sorted(body[:2] + body[4:52] for _, body in rows), want)
        expect("every record carries the cookie",
               all(COOKIE in attrs for attrs, _ in rows), True)
        for sk in (client, server, listener):
            sk.close()
    else:
        raise SystemExit(f"unknown mode {mode}")
    print("INET_DIAG_MODE_CHECK_PASS")


if __name__ == "__main__":
    main()
