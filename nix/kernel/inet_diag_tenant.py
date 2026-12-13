"""Paired tenant-connect and TCP diagnostic timing in the bounded KVM guest."""
import collections
import contextlib
import gzip
import importlib.machinery
import importlib.util
import json
import math
import os
from pathlib import Path
import shutil
import socket
import struct
import sys
import time
import traceback

CLOCK = time.monotonic_ns
SECOND = 10**9
OUT = Path("/evidence")
# Little-endian guest monotonic start and end timestamps, followed by errno.
ATTEMPT = struct.Struct("<QQI")
# INET_DIAG_REQ_BYTECODE: accept source ports >= 30000, reject probe sockets.
FILTER = struct.pack("=HHBBHHH", 12, 1, 2, 8, 12, 0, 30000)


def load(name, path):
    loader = importlib.machinery.SourceFileLoader(name, path)
    spec = importlib.util.spec_from_loader(name, loader)
    module = importlib.util.module_from_spec(spec)
    loader.exec_module(module)
    return module


def sleep_until(deadline):
    time.sleep(max(0, deadline - CLOCK()) / SECOND)


def probe(diag, namespace, start, stop, raw):
    os.sched_setaffinity(0, {1})
    diag.setns(namespace)
    linger = struct.pack("=ii", 1, 0)
    with socket.socket() as listener, raw.open("wb", buffering=262144) as output:
        listener.bind(("127.0.0.1", 19000))
        listener.listen()
        address = listener.getsockname()
        sleep_until(start)
        while CLOCK() < stop:
            with socket.socket() as client:
                client.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, linger)
                began = CLOCK()
                error = client.connect_ex(address)
                end = CLOCK()
                if not error:
                    server, _ = listener.accept()
                    client.close()
                    server.close()
                output.write(ATTEMPT.pack(began, end, error))


def run_block(diag, namespace, sample, mode, prefix, count, period, expected):
    raw = Path("/tmp/attempts.bin")
    start = CLOCK() + SECOND
    stop = start + count * period
    lockstat = Path("/proc/lock_stat")
    instrument = "tenant_fixture=" in Path("/proc/cmdline").read_text()
    if instrument:
        lockstat.write_text("0")
        Path("/proc/sys/kernel/lock_stat").write_text("1")
    pid = os.fork()
    if not pid:
        try:
            probe(diag, namespace, start, stop, raw)
        except BaseException:
            traceback.print_exc()
            os._exit(1)
        os._exit(0)
    sched = None
    if os.environ.get("TENANT_SCHED"):
        sched = load("scheduler", os.environ["TENANT_SCHED"])
        sched.start(pid, OUT, prefix)
    polls = []
    try:
        for i in range(count):
            # Center polls in intervals so replay windows have data on both sides.
            sleep_until(start + i * period + period // 2)
            if mode != "idle":
                stats, ids = sample()
                diag.check(ids == expected, "poll identity mismatch")
                polls.append(stats)
    finally:
        _, status = os.waitpid(pid, 0)
        diag.check(os.waitstatus_to_exitcode(status) == 0, "tenant probe failed")
    if sched:
        sched.finish(OUT, prefix)
    if instrument:
        Path("/proc/sys/kernel/lock_stat").write_text("0")
        (OUT / (prefix + ".lockstat")).write_text(lockstat.read_text())
    trace = OUT / (prefix + ".bin.gz")
    with raw.open("rb") as source, gzip.open(trace, "wb", compresslevel=1) as dest:
        shutil.copyfileobj(source, dest)
    raw.unlink()
    block = dict(start=start, stop=stop, polls=polls, trace=trace.name)
    (OUT / (prefix + ".json")).write_text(json.dumps(block))
    return block


def measure(block, reference, per_poll=None):
    windows = [(p["start_ns"] - reference["start_ns"] + block["start"],
                p["wall_ns"]) for p in reference["polls"]]
    hist = collections.Counter()
    overlap = collections.Counter()
    errors = 0
    index = 0
    with gzip.open(OUT / block["trace"], "rb") as trace:
        while chunk := trace.read(ATTEMPT.size * 8192):
            for start, end, error in ATTEMPT.iter_unpack(chunk):
                while index < len(windows) and sum(windows[index]) <= start:
                    index += 1
                inside = index < len(windows) and windows[index][0] < end
                if inside and per_poll is not None:
                    successes, failures = per_poll[index]
                    if error:
                        failures[error] += 1
                    else:
                        successes[end-start] += 1
                if error:
                    errors += 1
                    continue
                hist[end-start] += 1
                if inside:
                    overlap[end-start] += 1
    if not hist:
        raise ValueError("empty tenant trace")
    return hist, overlap, errors


def quantile(hist, fraction):
    target = math.ceil(hist.total() * fraction)
    for value in sorted(hist):
        target -= hist[value]
        if target <= 0:
            return value


def fixture(bench, diag, kind, boot, rounds):
    listeners = kind == "listeners"
    modes = ["idle", "local", "global"]
    order = modes[boot:] + modes[:boot]
    period = (1 if rounds == 1 else 10) * SECOND
    with bench.workload(diag, 16, 0 if listeners else 128,
                        "private" if kind == "private" else "shared",
                        32 if listeners else 1) as (host, entries), contextlib.ExitStack() as stack:
        diag.setns(entries[1][0])
        Path("/proc/sys/net/ipv4/ip_local_port_range").write_text("20000 25000")
        diag.setns(host)
        collectors = {m: stack.enter_context(contextlib.closing(
            bench.Collector(diag, host, entries, m))) for m in ("local", "global")}

        def sample(mode):
            return collectors[mode].sample(states=1024 if listeners else 2, attrs=FILTER)

        expected = sample("local")[1]
        diag.check(len(expected) == (1024 if listeners else 512), "fixture count")
        totals = {}
        for batch in range(1 if rounds == 1 else 6):
            blocks = {}
            for mode in order:
                for m in collectors:
                    diag.check(sample(m)[1] == expected, "pre-block parity")
                if batch == 0:
                    for _ in range(2):
                        if mode != "idle":
                            sample(mode)
                        time.sleep(period / SECOND)
                blocks[mode] = run_block(diag, entries[1][0], lambda: sample(mode),
                                         mode, f"{kind}-{batch}-{mode}", rounds, period, expected)
                for m in collectors:
                    diag.check(sample(m)[1] == expected, "post-block parity")
            for mode in collectors:
                reference = dict(start_ns=blocks[mode]["start"], polls=blocks[mode]["polls"])
                for arm in (mode, "idle"):
                    hist, overlap, errors = measure(blocks[arm], reference)
                    full, during, counts = totals.setdefault((mode, arm), (
                        collections.Counter(), collections.Counter(), collections.Counter()))
                    full.update(hist)
                    during.update(overlap)
                    counts.update(errors=errors, seconds=rounds * period // SECOND)
            if all(during.total() >= 1000 for _, during, _ in totals.values()):
                break
        for (ref, arm), (full, during, counts) in totals.items():
            result = dict(fixture=kind, boot=boot, reference=ref, mode=arm, **counts,
                          connections=full.total(), overlap=during.total(),
                          p50_ns=quantile(full, .5), p99_ns=quantile(full, .99),
                          overlap_p50_ns=quantile(during, .5), overlap_p99_ns=quantile(during, .99),
                          conclusive=during.total() >= 1000)
            print("TENANT_RESULT", json.dumps(result), flush=True)


if __name__ == "__main__":
    bench = load("bench", sys.argv[1])
    diag = load("diag", sys.argv[2])
    params = dict(arg.split("=", 1) for arg in Path("/proc/cmdline").read_text().split() if "=" in arg)
    boot, rounds = int(params["tenant_boot"]), int(params["tenant_rounds"])
    if boot not in range(3) or rounds not in (1, 10):
        raise ValueError("invalid boot rotation or round count")
    os.sched_setaffinity(0, {0})
    diag.sysctl(1)
    try:
        fixtures = ("shared", "private", "listeners")
        if "tenant_fixture" in params:
            assert params["tenant_fixture"] in fixtures
            fixtures = (params["tenant_fixture"],)
        if os.environ.get("TENANT_SCHED"):
            fixtures = ("shared",)
        for kind in fixtures:
            fixture(bench, diag, kind, boot, rounds)
    finally:
        diag.sysctl(0)
    print("INET_DIAG_TENANT_PASS", flush=True)
