#!/usr/bin/env python3
"""Scale benchmark for TCP inet_diag dumps. Run as root in a disposable guest.

Builds socket fixtures (never timed) and runs the compiled client against
them. The workloads answer the questions in
kernel/inet-diag-all-netns/BENCHMARKING.md; each sample line is labelled
q<question>-<variant>. Raw samples are the client's INET_DIAG_BENCH_* lines.
"""
import argparse
from collections import Counter
from collections.abc import Callable
import ctypes
import fcntl
import functools
import gzip
import json
import os
import resource
import signal
import socket
import struct
import subprocess
import time
from types import TracebackType
from typing import Final, Self, TypedDict

GLOBAL: Final = 22
SYSCTL: Final = "/proc/sys/net/core/sock_diag_all_netns"
CHILD_EHASH: Final = "/proc/sys/net/ipv4/tcp_child_ehash_entries"
PORT_RANGE: Final = "/proc/sys/net/ipv4/ip_local_port_range"
PORTS: Final = "1024 65000"
PER_LISTENER: Final = 20000  # stay inside the ephemeral port range per destination
LISTEN: Final = 1 << 10
LINGER_RESET: Final = struct.pack("=ii", 1, 0)  # close with a reset: no TIME_WAIT left


class Split(TypedDict):
    sockets: int
    namespaces: list[int]


class Load(TypedDict):
    sockets: int
    seconds: int


class Tenant(TypedDict):
    tables: list[tuple[int, int]]
    seconds: int


class Profile(TypedDict):
    rounds: int
    q1_sockets: list[int]
    q2: Split
    q3: Split
    q4_namespaces: int
    q5: list[tuple[int, int]]
    q7: Load
    q8_rounds: int
    tenant: Tenant


PROFILES: Final[dict[str, Profile]] = {
    # question -> parameters; smoke only proves the harness works.
    "smoke": {
        "rounds": 2,
        "q1_sockets": [200, 2000],
        "q2": {"sockets": 2000, "namespaces": [1, 8]},
        "q3": {"sockets": 4000, "namespaces": [1, 8]},
        "q4_namespaces": 64,
        "q5": [(4096, 16)],
        "q7": {"sockets": 2000, "seconds": 2},
        "q8_rounds": 2,
        "tenant": {"tables": [(4096, 2)], "seconds": 2},
    },
    "scale": {
        "rounds": 10,
        "q1_sockets": [1000, 100000, 500000],
        "q2": {"sockets": 100000, "namespaces": [1, 100, 1000]},
        "q3": {"sockets": 500000, "namespaces": [1, 100, 10000]},
        "q4_namespaces": 10000,
        "q5": [(4096, 1000), (65536, 250)],
        "q7": {"sockets": 100000, "seconds": 10},
        "q8_rounds": 5,
        # (buckets per private table, namespaces); 16M is the sysctl maximum.
        "tenant": {"tables": [(65536, 16), (1 << 20, 16), (1 << 24, 1), (1 << 24, 8)],
                   "seconds": 10},
    },
}


def note(kind: str, **fields: object) -> None:
    print(f"INET_DIAG_SCALE_{kind} {json.dumps(fields, sort_keys=True)}", flush=True)


def lo_up() -> None:
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sk:
        req = struct.pack("16sH14s", b"lo", 0, b"")
        flags = struct.unpack("16sH14s", fcntl.ioctl(sk, 0x8913, req))[1]
        fcntl.ioctl(sk, 0x8914, struct.pack("16sH14s", b"lo", flags | 1, b""))


def write_sysctl(path: str, value: str) -> None:
    with open(path, "w", encoding="ascii") as out:
        out.write(value)


def connections(count: int, keep: list[int]) -> None:
    """Open @count established loopback connections in the current netns."""
    for start in range(0, count, PER_LISTENER):
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.bind(("127.0.0.1", 0))
        listener.listen(1024)
        address = listener.getsockname()
        for _ in range(min(PER_LISTENER, count - start)):
            client = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            client.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, LINGER_RESET)
            client.connect(address)
            server, _ = listener.accept()
            server.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, LINGER_RESET)
            keep.append(client.detach())
            keep.append(server.detach())
        keep.append(listener.detach())


def become_tenant() -> None:
    """Drop to an unprivileged user that owns a new user and network namespace."""
    os.setgroups([])
    os.setgid(65534)
    os.setuid(65534)
    # setuid cleared the dumpable flag; restore it to own /proc/self/*_map.
    if ctypes.CDLL(None, use_errno=True).prctl(4, 1, 0, 0, 0):
        raise OSError(ctypes.get_errno(), "PR_SET_DUMPABLE")
    os.unshare(os.CLONE_NEWUSER | os.CLONE_NEWNET)
    for name, value in (("setgroups", "deny"), ("uid_map", "0 65534 1"),
                        ("gid_map", "0 65534 1")):
        write_sysctl(f"/proc/self/{name}", value)


def fixture_child(report: int, namespaces: int, sockets: int, entries: int,
                  in_init: bool, unprivileged: bool) -> None:
    """Build the fixture, report the namespace fds, then sleep until killed."""
    keep: list[int] = []
    ns_fds: list[int] = []
    if unprivileged:
        become_tenant()
    host = os.open("/proc/self/ns/net", os.O_RDONLY)
    if in_init:
        connections(sockets // 2, keep)
    else:
        write_sysctl(CHILD_EHASH, str(entries))
        per_ns = sockets // 2 // namespaces
        for _ in range(namespaces):
            os.unshare(os.CLONE_NEWNET)
            lo_up()
            # A new netns has the default range, which PER_LISTENER overfills.
            if per_ns:
                write_sysctl(PORT_RANGE, PORTS)
            ns_fds.append(os.open("/proc/self/ns/net", os.O_RDONLY))
            # One listener even when empty, so every namespace is observable.
            if per_ns:
                connections(per_ns, keep)
            else:
                listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                listener.bind(("127.0.0.1", 0))
                listener.listen(1)
                keep.append(listener.detach())
            os.setns(host, os.CLONE_NEWNET)
        write_sysctl(CHILD_EHASH, "0")
    os.write(report, json.dumps(ns_fds).encode() + b"\n")
    signal.pause()


class Fixture:
    """Sockets and namespaces owned by a child process; killing it frees them."""

    def __init__(self, namespaces: int = 1, sockets: int = 0, entries: int = 0,
                 in_init: bool = False, unprivileged: bool = False) -> None:
        began = time.monotonic()
        rfd, wfd = os.pipe()
        self.pid = os.fork()
        if self.pid == 0:
            os.close(rfd)
            try:
                fixture_child(wfd, namespaces, sockets, entries, in_init, unprivileged)
            finally:
                os._exit(1)
        os.close(wfd)
        with os.fdopen(rfd, encoding="ascii") as src:
            line = src.readline()
        if not line:
            raise RuntimeError("fixture child failed")
        self.ns_paths: list[str] = [f"/proc/{self.pid}/fd/{fd}" for fd in json.loads(line)]
        note("FIXTURE", namespaces=0 if in_init else namespaces, sockets=sockets,
             private_entries=entries, unprivileged=unprivileged,
             build_seconds=round(time.monotonic() - began, 2))

    def close(self) -> None:
        os.kill(self.pid, signal.SIGKILL)
        os.waitpid(self.pid, 0)
        time.sleep(2)  # let cleanup_net retire the namespaces

    def __enter__(self) -> Self:
        return self

    def __exit__(self, exc_type: type[BaseException] | None,
                 exc: BaseException | None, tb: TracebackType | None) -> None:
        self.close()


class Bench:
    def __init__(self, args: argparse.Namespace) -> None:
        self.client_path: str = args.client
        self.perf_path: str | None = args.perf
        self.profile: Profile = PROFILES[args.profile]
        self.patched: bool = args.kernel != "control"

    def client(self, label: str, *extra: str, netns: str | None = None) -> None:
        subprocess.run(self.command(label, *extra, netns=netns), check=True)

    def capture(self, label: str, *extra: str) -> str:
        return subprocess.run(self.command(label, *extra), check=True,
                              capture_output=True, text=True).stdout

    def command(self, label: str, *extra: str, netns: str | None = None) -> list[str]:
        cmd = [self.client_path, "--label", label,
               "--repeat", str(self.profile["rounds"])]
        if netns:
            cmd += ["--setns", netns]
        return cmd + list(extra)

    def glob(self, label: str, *extra: str) -> None:
        if self.patched:
            self.client(label, "--global", *extra)

    def perf(self, label: str, *client_args: str) -> None:
        """Counters and a call graph for one workload, when perf is present."""
        perf = self.perf_path
        if not perf:
            return
        base = [self.client_path, "--label", f"{label}-perf", "--repeat", "5", *client_args]
        events = "cycles,instructions,cache-misses,LLC-load-misses"
        note("PERF", label=label, tool="stat")
        subprocess.run([perf, "stat", "-e", events, "--"] + base, check=False)
        data = f"/tmp/{label}.perf"
        subprocess.run([perf, "record", "-q", "-g", "-o", data, "--"] + base,
                       check=False, stdout=subprocess.DEVNULL)
        note("PERF", label=label, tool="report")
        subprocess.run([perf, "report", "-i", data, "--stdio", "--no-children",
                        "--percent-limit", "1.5", "-g", "none"], check=False)

    def q1(self) -> None:
        """Does the patch slow ordinary local dumps? Sockets live in init_net."""
        for sockets in self.profile["q1_sockets"]:
            with Fixture(sockets=sockets, in_init=True):
                self.client(f"q1-local-s{sockets}")
                self.client(f"q1-local-filtered-s{sockets}", "--states", str(LISTEN))
                if sockets == self.profile["q1_sockets"][-1]:
                    self.perf(f"q1-local-s{sockets}")

    def q2_q6(self) -> None:
        """Global against N local dumps; then the same dump with small buffers."""
        cfg = self.profile["q2"]
        for count in cfg["namespaces"]:
            with Fixture(namespaces=count, sockets=cfg["sockets"]) as fix:
                self.glob(f"q2-global-n{count}")
                for path in fix.ns_paths:
                    self.client(f"q2-local-n{count}", "--repeat", "1", "--warmup", "0",
                                netns=path)
                if count == cfg["namespaces"][1]:
                    for size in (32768, 1 << 20):
                        self.glob(f"q6-global-buf{size}", "--rcvbuf", str(size),
                                  "--bufsize", str(size))

    def q3(self) -> None:
        """Cost per socket in shared tables as namespaces multiply."""
        cfg = self.profile["q3"]
        for count in cfg["namespaces"]:
            with Fixture(namespaces=count, sockets=cfg["sockets"]):
                self.glob(f"q3-global-n{count}")
                self.glob(f"q3-global-filtered-n{count}", "--states", str(LISTEN))
                if self.patched:
                    self.perf(f"q3-global-n{count}", "--global")

    def q4_q9(self) -> None:
        """Namespace enumeration, and admission alone (no states requested)."""
        count = self.profile["q4_namespaces"]
        with Fixture(namespaces=count):
            self.glob(f"q4-enumerate-n{count}", "--states", str(LISTEN))
            self.glob(f"q9-admission-n{count}", "--states", "0")
        self.glob("q9-admission-n0", "--states", "0")

    def q5(self) -> None:
        """Walking many private established tables holding few sockets."""
        for entries, count in self.profile["q5"]:
            with Fixture(namespaces=count, sockets=count * 4, entries=entries):
                self.glob(f"q5-private-e{entries}-n{count}")

    def sparse(self) -> None:
        """Hold returned rows fixed while varying the number of empty buckets."""
        def measure(label: str, records: int, *flags: str) -> None:
            output = self.capture(label, *flags)
            samples = [json.loads(line.removeprefix("INET_DIAG_BENCH_SAMPLE "))
                       for line in output.splitlines() if line.startswith("INET_DIAG_BENCH_SAMPLE ")]
            if len(samples) != self.profile["rounds"] or any(s["records"] != records for s in samples):
                raise RuntimeError(f"{label}: expected {self.profile['rounds']} dumps of {records} rows")
            print(output, end="", flush=True)
            if self.perf_path:
                self.sample_ips(self.perf_path, label, *flags)

        for entries in (4096, 65536):
            with Fixture(namespaces=128, sockets=512, entries=entries):
                measure(f"sparse-global-e{entries}", 640, "--global")
        with Fixture(sockets=32768, in_init=True):
            measure("dense-local", 32769)
            measure("dense-global", 32769, "--global")

    def tenantcost(self) -> None:
        """Empty private tables sized by an unprivileged namespace owner."""
        cfg = self.profile["tenant"]
        note("PREEMPT", **kernel_config("CONFIG_PREEMPT", "CONFIG_HZ="))
        for entries, count in cfg["tables"]:
            before = mem_available_kib()
            with Fixture(namespaces=count, entries=entries, unprivileged=True):
                note("TENANT_MEMORY", entries=entries, namespaces=count,
                     kib=before - mem_available_kib())
                self.glob(f"tenant-global-e{entries}-n{count}")
                if (entries, count) != cfg["tables"][-1]:
                    continue
                # Who runs first when a sleeper shares the collector's CPU?
                for mode, policy in (("none", None), ("global", os.SCHED_OTHER),
                                     ("global-idle", os.SCHED_IDLE)):
                    poller: subprocess.Popen[bytes] | None = None
                    if policy is not None:
                        poller = subprocess.Popen(
                            [self.client_path, "--label", f"tenant-wake-{mode}", "--global",
                             "--seconds", str(cfg["seconds"] + 1)],
                            preexec_fn=functools.partial(pin, policy))
                    wake_latency(f"tenant-wake-{mode}", cfg["seconds"])
                    if poller:
                        poller.wait()

    def sample_ips(self, perf: str, label: str, *flags: str) -> None:
        # A software event works even when KVM does not expose hardware counters.
        data = f"/tmp/{label}.perf"
        subprocess.run([perf, "record", "-q", "-e", "cpu-clock:k", "-c", "1000000",
                        "-o", data, "--", self.client_path, "--label", label,
                        "--seconds", "4", *flags], check=True)
        output = subprocess.check_output(
            [perf, "script", "-i", data, "--kallsyms", "/proc/kallsyms",
             "-F", "ip,sym,symoff"], text=True)
        symbols: Counter[str] = Counter()
        offsets: Counter[str] = Counter()
        for line in output.splitlines():
            fields = line.split()
            if len(fields) < 2:
                continue
            symbol = fields[1].split("+", 1)[0]
            symbols[symbol] += 1
            if symbol == "tcp_diag_dump_table":
                offsets[fields[1]] += 1
        if not offsets:
            raise RuntimeError(f"{label}: no symbolized TCP table-walk samples")
        note("IPS", label=label, event="cpu-clock:k", period_ns=1000000,
             samples=sum(symbols.values()), symbols=symbols.most_common(20),
             walk_offsets=offsets.most_common(10))
        os.unlink(data)

    def q7(self) -> None:
        """Connection latency in init_net while a collector polls flat out."""
        cfg = self.profile["q7"]
        modes: list[tuple[str, list[str] | None]] = [("none", None), ("local", [])]
        if self.patched:
            modes.append(("global", ["--global"]))
        with Fixture(namespaces=4, sockets=cfg["sockets"]):
            for name, extra in modes:
                poller = None
                if extra is not None:
                    poller = subprocess.Popen(
                        [self.client_path, "--label", f"q7-{name}",
                         "--seconds", str(cfg["seconds"] + 1)] + extra)
                load(f"q7-{name}", cfg["seconds"])
                if poller:
                    poller.wait()

    def q8(self) -> None:
        """How long does a reader that stops reading delay namespace teardown?"""
        if not self.patched:
            return
        with Fixture(namespaces=2, sockets=4000):
            for index in range(self.profile["q8_rounds"]):
                name, link = f"q8-{index}", f"q8l{index}"
                subprocess.run(["ip", "netns", "add", name], check=True)
                subprocess.run(["ip", "link", "add", link, "type", "veth", "peer",
                                "name", "peer", "netns", name], check=True)
                with socket.socket(socket.AF_NETLINK, socket.SOCK_RAW, 4) as sk:
                    sk.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4096)
                    req = struct.pack("=BBBBI", socket.AF_INET, 6, 2, 0, 0xFFFFFFFF)
                    req += bytes(40) + b"\xff" * 8
                    sk.send(struct.pack("=IHHII", 16 + len(req), GLOBAL, 0x301, 1, 0) + req)
                    sk.recv(1 << 20, socket.MSG_PEEK)
                    began = time.monotonic()
                    subprocess.run(["ip", "netns", "del", name], check=True)
                    stalled = wait_gone(link, 3)
                    held = stalled is None
                closed = wait_gone(link, 10)
                note("TEARDOWN", round=index, held_by_stalled_reader=held,
                     seconds_while_stalled=stalled,
                     seconds_total=round(time.monotonic() - began, 3) if closed is not None else None)


def kernel_config(*prefixes: str) -> dict[str, list[str]]:
    with gzip.open("/proc/config.gz", "rt", encoding="ascii") as src:
        return {"set": [line.strip() for line in src if line.startswith(prefixes)]}


def mem_available_kib() -> int:
    with open("/proc/meminfo", encoding="ascii") as src:
        for line in src:
            if line.startswith("MemAvailable:"):
                return int(line.split()[1])
    raise RuntimeError("no MemAvailable")


WAKE_CPU: Final = 1


def pin(policy: int | None = None) -> None:
    os.sched_setaffinity(0, {WAKE_CPU})
    if policy is not None:
        os.sched_setscheduler(0, policy, os.sched_param(0))


def wake_latency(label: str, seconds: int) -> None:
    """Sleep 1 ms in a loop on the collector's CPU; report how late we wake."""
    everywhere = os.sched_getaffinity(0)
    pin()
    late: list[int] = []
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        began = time.perf_counter_ns()
        time.sleep(0.001)
        late.append(time.perf_counter_ns() - began - 1_000_000)
    os.sched_setaffinity(0, everywhere)
    late.sort()
    note("WAKE", label=label, wakeups=len(late), p50_ns=late[len(late) // 2],
         p99_ns=late[len(late) * 99 // 100], max_ns=late[-1])


def wait_gone(link: str, limit: float) -> float | None:
    """Seconds until @link disappears, or None if it outlives @limit."""
    began = time.monotonic()
    while time.monotonic() - began < limit:
        if not os.path.exists(f"/sys/class/net/{link}"):
            return round(time.monotonic() - began, 3)
        time.sleep(0.002)
    return None


def load(label: str, seconds: int) -> None:
    """Connect, exchange a byte and close in a loop; report the latencies."""
    listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    listener.bind(("127.0.0.1", 0))
    listener.listen(64)
    address = listener.getsockname()
    samples: list[int] = []
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        began = time.perf_counter_ns()
        client = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        client.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, LINGER_RESET)
        client.connect(address)
        server, _ = listener.accept()
        client.send(b"x")
        server.recv(1)
        server.close()
        client.close()
        samples.append(time.perf_counter_ns() - began)
    listener.close()
    samples.sort()
    note("LOAD", label=label, connections=len(samples),
         per_second=round(len(samples) / seconds, 1),
         p50_ns=samples[len(samples) // 2], p99_ns=samples[len(samples) * 99 // 100],
         max_ns=samples[-1])


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--client", required=True)
    parser.add_argument("--kernel", choices=("control", "snapshot", "cursor"), required=True)
    parser.add_argument("--profile", choices=sorted(PROFILES), default="smoke")
    parser.add_argument("--perf")
    parser.add_argument("--only", default="", help="comma separated questions, e.g. q1,q3")
    args = parser.parse_args()

    write_sysctl("/proc/sys/fs/nr_open", "4194304")
    resource.setrlimit(resource.RLIMIT_NOFILE, (4194304, 4194304))
    write_sysctl(PORT_RANGE, PORTS)
    write_sysctl("/proc/sys/net/core/somaxconn", "4096")
    lo_up()
    bench = Bench(args)
    note("METADATA", kernel=args.kernel, profile=args.profile,
         uname=os.uname().release, cpus=os.cpu_count(), parameters=bench.profile)

    wanted = set(filter(None, args.only.split(",")))
    questions: list[tuple[str, Callable[[], None]]] = [
        ("q1", bench.q1), ("q3", bench.q3), ("q2", bench.q2_q6), ("q4", bench.q4_q9),
        ("q5", bench.q5), ("q8", bench.q8), ("q7", bench.q7)]
    for name, run in (("sparse", bench.sparse), ("tenantcost", bench.tenantcost)):
        if name in wanted:
            questions.append((name, run))
    for name, run in questions:
        if wanted and name not in wanted:
            continue
        if bench.patched:
            write_sysctl(SYSCTL, "0" if name == "q1" else "1")
        note("BEGIN", question=name)
        run()
    print("INET_DIAG_SCALE_PASS", flush=True)


if __name__ == "__main__":
    try:
        main()
    except BaseException:
        print("INET_DIAG_BENCHMARK_FAIL", flush=True)
        raise
