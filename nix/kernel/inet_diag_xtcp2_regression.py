#!/usr/bin/env python3
"""Run xtcp2's existing regressions and namespace lifecycle on the test kernel."""
import ctypes
import http.client
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import time


def check(value, message):
    if not value:
        raise AssertionError(message)


def until(action, message):
    deadline = time.monotonic() + 45
    while time.monotonic() < deadline:
        try:
            if action():
                return
        except (OSError, http.client.HTTPException):
            pass
        time.sleep(0.1)
    raise AssertionError(message)


def metrics(path):
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
        sk.settimeout(3)
        sk.connect(str(path))
        sk.sendall(b"GET /metrics HTTP/1.0\r\nAuthorization: Bearer kernel-test-token\r\n\r\n")
        response = http.client.HTTPResponse(sk)
        response.begin()
        check(response.status == 200, f"metrics HTTP {response.status}")
        return response.read().decode("ascii")


def count(text, function, variable):
    return sum(float(value) for labels, value in
               re.findall(r'^xtcp_counts\{([^}]+)\} ([0-9.e+]+)$', text, re.M)
               if f'function="{function}"' in labels and f'variable="{variable}"' in labels)


def live(text):
    return count(text, "netNamespaceInstance", "start") - count(text, "delete", "delete")


def workload(name, channel):
    if name:
        fd = os.open(f"/run/netns/{name}", os.O_RDONLY)
        rc = ctypes.CDLL(None, use_errno=True).setns(fd, 0x40000000)
        os.close(fd)
    else:
        rc = ctypes.CDLL(None, use_errno=True).unshare(0x40000000)
    check(rc == 0, "workload namespace entry")
    subprocess.run(["ip", "link", "set", "lo", "up"], check=True)
    sockets, ports = [], []
    for family, address in ((socket.AF_INET, "127.0.0.1"), (socket.AF_INET6, "::1")):
        listener = socket.socket(family, socket.SOCK_STREAM)
        if family == socket.AF_INET6:
            listener.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
        listener.bind((address, 0))
        listener.listen(1)
        client = socket.socket(family, socket.SOCK_STREAM)
        client.connect(listener.getsockname())
        server, _ = listener.accept()
        sockets.extend((listener, client, server))
        ports.append((family, listener.getsockname()[1]))
    channel.send(json.dumps([os.stat("/proc/self/ns/net").st_ino, ports]).encode())
    check(channel.recv(8) == b"stop", "workload stop handshake")
    for sk in sockets:
        sk.close()


def has_records(output, inode, ports):
    if not output.exists():
        return False
    # Exclude an incomplete final line while the daemon appends.
    rows = [json.loads(line) for line in output.read_bytes().split(b"\n")[:-1]]
    found = {(int(row.get("inetDiagMsgFamily", 0)),
              int(row.get("inetDiagMsgSocketSourcePort", 0))) for row in rows
             if int(row.get("netnsInode", 0)) == inode}
    return set(map(tuple, ports)).issubset(found)


def lifecycle(binary, policy):
    root = Path(f"/tmp/xtcp-regression-{policy}")
    root.mkdir()
    token, endpoint, output = root / "token", root / "metrics.sock", root / "records.jsonl"
    token.write_text("kernel-test-token\n")
    token.chmod(0o600)
    with (root / "daemon.log").open("w") as log:
        daemon = subprocess.Popen([
            binary, "-dest", f"file:{output}", "-marshal", "jsonl",
            "-frequency", "2s", "-timeout", "1s", "-pollJitterPct", "0",
            "-netlinkers", "1", "-modulus", "1", "-resolveContainerId=false",
            "-linkMonitor=false",
            f"-listener=name=test,serves=health+metrics,address={endpoint},tokenFile={token}",
        ], stdout=log, stderr=subprocess.STDOUT)
        try:
            def ready():
                check(daemon.poll() is None, "daemon exited before becoming ready")
                return bool(metrics(endpoint))
            until(ready, "daemon metrics never became ready")
            print(f"# xtcp2 ready with host policy={policy}", flush=True)
            for index in range(2):
                # The default host collector is initialized separately; this
                # counter tracks additional namespace instances only.
                baseline = live(metrics(endpoint))
                name = f"xtcp-regression-{policy}" if index == 0 else None
                if name:
                    subprocess.run(["ip", "netns", "add", name], check=True)
                parent, child = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
                parent.settimeout(30)
                pid = os.fork()
                if pid == 0:
                    parent.close()
                    try:
                        workload(name, child)
                        os._exit(0)
                    except BaseException as error:
                        print(f"xtcp workload failed: {error}", flush=True)
                        os._exit(1)
                child.close()
                reaped = False
                try:
                    inode, ports = json.loads(parent.recv(1024))
                    until(lambda: live(metrics(endpoint)) >= baseline + 1,
                          "daemon failed to discover namespace")
                    until(lambda: has_records(output, inode, ports),
                          f"IPv4/IPv6 records missing for namespace {inode}")
                    parent.send(b"stop")
                    _, status = os.waitpid(pid, 0)
                    reaped = True
                    check(os.waitstatus_to_exitcode(status) == 0, "workload child failed")
                finally:
                    parent.close()
                    if not reaped:
                        try:
                            os.kill(pid, 9)
                        except ProcessLookupError:
                            pass
                        os.waitpid(pid, 0)
                    if name:
                        subprocess.run(["ip", "netns", "del", name], check=True)
                until(lambda: live(metrics(endpoint)) == baseline,
                      "daemon failed to retire namespace")
                print(f"XTCP2_INET_DIAG_LIFECYCLE policy={policy} "
                      f"named={bool(name)} inode={inode} ports={ports} PASS", flush=True)
            check(daemon.poll() is None, "daemon exited during lifecycle")
            daemon.terminate()
            check(daemon.wait(timeout=15) == 0, "daemon shutdown failed")
        finally:
            if daemon.poll() is None:
                daemon.kill()
                daemon.wait()
            print((root / "daemon.log").read_text(), flush=True)


def main():
    binary, tests = sys.argv[1:]
    subprocess.run([
        tests, "-test.v", "-test.count=1", "-test.timeout=3m",
        "-test.run=Test(NsChurn|NamespaceChurn|Reconcile_|NetlinkerDump_|NetlinkerSyscall_)",
    ], check=True, cwd=Path(tests).parents[1] / "pkg/xtcp")
    policy = Path("/proc/sys/net/core/sock_diag_all_netns")
    original = policy.read_text()
    try:
        for value in (0, 1):
            policy.write_text(str(value))
            lifecycle(binary, value)
    finally:
        policy.write_text(original)
    print("XTCP2_INET_DIAG_REGRESSION_PASS", flush=True)


if __name__ == "__main__":
    try:
        main()
    except BaseException:
        print("XTCP2_INET_DIAG_REGRESSION_FAIL", flush=True)
        raise
