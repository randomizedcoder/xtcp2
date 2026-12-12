#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-only
"""Paired TCP dump samples; run only inside the dedicated disposable guest."""
import argparse
import contextlib
import importlib.machinery
import importlib.util
import json
import os
from pathlib import Path
import random
import resource
import socket
import struct
import subprocess
import sys
import time


def emit(kind, **fields):
    print("INET_DIAG_BENCHMARK_" + kind + " " + json.dumps(fields, sort_keys=True), flush=True)


class Meter:
    """Keep the selftest's complete wire validation while counting I/O."""
    def __init__(self, sk):
        self.sk = sk
        self.reset()

    def reset(self):
        self.requests = self.tx_bytes = self.datagrams = self.rx_bytes = 0

    def send(self, data):
        size = self.sk.send(data)
        self.requests += 1
        self.tx_bytes += size
        return size

    def recvmsg(self, size):
        result = self.sk.recvmsg(size)
        self.datagrams += 1
        self.rx_bytes += len(result[0])
        return result

    def settimeout(self, timeout):
        self.sk.settimeout(timeout)


@contextlib.contextmanager
def workload(diag, count, connections, ehash, listeners_per_family=1):
    host = os.open("/proc/self/ns/net", os.O_RDONLY)
    namespaces, descriptors, peers, entries = [], [host], [], []
    setting = Path("/proc/sys/net/ipv4/tcp_child_ehash_entries")
    original = setting.read_text()
    try:
        for index in range(count):
            if index:
                private = ehash == "private" or (ehash == "mixed" and index % 2 == 1)
                setting.write_text("4096" if private else "0")
                name = f"diag-bench-{index}"
                subprocess.run(["ip", "netns", "add", name], check=True)
                namespaces.append(name)
                descriptors.append(os.open(f"/run/netns/{name}", os.O_RDONLY))
            diag.setns(descriptors[index])
            subprocess.run(["ip", "link", "set", "lo", "up"], check=True)
            table = int(Path("/proc/sys/net/ipv4/tcp_ehash_entries").read_text())
            if index:
                diag.check(table == 4096 if private else table < 0, "benchmark ehash mode")
            for family, address in ((socket.AF_INET, "127.0.0.1"), (socket.AF_INET6, "::1")):
                listener = socket.socket(family, socket.SOCK_STREAM)
                peers.append(listener)
                if family == socket.AF_INET6:
                    listener.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
                listener.bind((address, 0))
                listener.listen(128)
                for _ in range(listeners_per_family - 1):
                    extra = socket.socket(family, socket.SOCK_STREAM)
                    peers.append(extra)
                    extra.bind((address, 0))
                    extra.listen(128)
                # Keep the total established socket count independent of netns count.
                for _ in range(connections // count + (index < connections % count)):
                    client = socket.socket(family, socket.SOCK_STREAM)
                    peers.append(client)
                    client.connect(listener.getsockname())
                    server, _ = listener.accept()
                    peers.append(server)
                cookie = struct.unpack("=Q", listener.getsockopt(socket.SOL_SOCKET, 71, 8))[0]
            entries.append((descriptors[index], cookie, table))
            diag.setns(host)
        setting.write_text(original)
        yield host, entries
    finally:
        diag.setns(host)
        setting.write_text(original)
        for peer in peers:
            peer.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("=ii", 1, 0))
            peer.close()
        for fd in descriptors:
            os.close(fd)
        for name in namespaces:
            subprocess.run(["ip", "netns", "del", name], check=True)


class Collector:
    def __init__(self, diag, host, entries, mode):
        self.diag, self.mode, self.sockets = diag, mode, []
        try:
            for fd, cookie, _ in entries if mode == "local" else [(host, None, None)]:
                diag.setns(fd)
                sk = diag.diag_socket()
                self.sockets.append((cookie, Meter(sk)))
                sk.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 1024 * 1024)
        except BaseException:
            self.close()
            raise
        finally:
            diag.setns(host)

    def close(self):
        for _, meter in self.sockets:
            meter.sk.close()

    def sample(self, states=2, attrs=b""):
        for _, meter in self.sockets:
            meter.reset()
        rows = []
        command = self.diag.LOCAL if self.mode == "local" else self.diag.GLOBAL
        cpu = resource.getrusage(resource.RUSAGE_SELF)
        began = time.perf_counter_ns()
        for cookie, meter in self.sockets:
            for family in (socket.AF_INET, socket.AF_INET6):
                result, _ = self.diag.dump(meter, command=command, family=family, states=states, attrs=attrs)
                rows.extend((cookie if cookie is not None else row[0], row) for row in result)
        wall = time.perf_counter_ns() - began
        after = resource.getrusage(resource.RUSAGE_SELF)
        stats = dict(mode=self.mode, wall_ns=wall, start_ns=began,
                     user_cpu_ns=round((after.ru_utime - cpu.ru_utime) * 1e9),
                     system_cpu_ns=round((after.ru_stime - cpu.ru_stime) * 1e9),
                     records=len(rows), collector_fds=len(self.sockets))
        for field in ("requests", "tx_bytes", "datagrams", "rx_bytes"):
            stats[field] = sum(getattr(meter, field) for _, meter in self.sockets)
        # Parity checks happen outside the timed collection/decoding interval.
        identities = {(cookie, self.diag.identity(row)) for cookie, row in rows}
        self.diag.check(len(identities) == len(rows), "duplicate benchmark socket")
        return stats, identities


def run(args, diag):
    control = args.kernel == "control"
    policy = Path(diag.SYSCTL)
    if control:
        diag.check(not policy.exists(), "benchmark control unexpectedly patched")
    else:
        diag.check(policy.read_text().strip() == "0", "benchmark expected default-off policy")
        diag.sysctl(1)
    smoke = args.profile == "smoke"
    counts, sizes = ([1, 3], [4, 12]) if smoke else ([1, 4, 16], [32, 128])
    warmups, repetitions = (1, 2) if smoke else (2, 7)
    rng = random.Random(7319)
    emit("METADATA", kernel=args.kernel, profile=args.profile,
         namespaces=counts, connections_per_family=sizes,
         child_ehash_modes=["shared", "private", "mixed"], warmups=warmups,
         repetitions=repetitions, order_seed=7319, threads=1,
         timing_scope="persistent-fd send/receive/validate/decode; excludes setup and parity",
         requires_kvm=not smoke)
    try:
        for count in counts:
            for connections in sizes:
                for ehash in ("shared", "private", "mixed"):
                    with workload(diag, count, connections, ehash) as (host, entries):
                        collectors = {}
                        try:
                            collectors["local"] = Collector(diag, host, entries, "local")
                            if not control:
                                collectors["global"] = Collector(diag, host, entries, "global")
                            _, expected = collectors["local"].sample()
                            diag.check(len(expected) == 4 * connections, "fixture socket count")
                            case = dict(namespaces=count, connections_per_family=connections,
                                        child_ehash=ehash, ehash_entries=[entry[2] for entry in entries])
                            for iteration in range(warmups + repetitions):
                                order = list(collectors)
                                rng.shuffle(order)
                                for position, mode in enumerate(order):
                                    stats, identities = collectors[mode].sample()
                                    diag.check(identities == expected, "benchmark local/global parity")
                                    diag.check(stats["requests"] == 2 * (count if mode == "local" else 1),
                                               "benchmark request count")
                                    emit("SAMPLE", **case, **stats, iteration=iteration - warmups,
                                         warmup=iteration < warmups, position=position)
                        finally:
                            for collector in collectors.values():
                                collector.close()
    finally:
        if not control:
            diag.sysctl(0)
    print("INET_DIAG_BENCHMARK_PASS", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--selftest", required=True)
    parser.add_argument("--kernel", choices=("control", "patched"), required=True)
    parser.add_argument("--profile", choices=("smoke", "full"), default="smoke")
    args = parser.parse_args()
    # Load the exact probe bytes shipped in patch 2, whose pathname has no .py suffix.
    loader = importlib.machinery.SourceFileLoader("inet_diag_probe", args.selftest)
    sys.dont_write_bytecode = True
    spec = importlib.util.spec_from_loader(loader.name, loader)
    diag = importlib.util.module_from_spec(spec)
    loader.exec_module(diag)
    run(args, diag)


if __name__ == "__main__":
    try:
        main()
    except Exception:
        print("INET_DIAG_BENCHMARK_FAIL", flush=True)
        raise
