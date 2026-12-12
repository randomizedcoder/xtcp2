"""Collect a guest scheduler trace for one tenant block in the diagnostic VM."""
from pathlib import Path
import os
import time

ROOT = Path("/sys/kernel/tracing")


def clock_exchange(out, tag):
    # Host timestamp falls between these guest monotonic timestamps.
    start = time.monotonic_ns()
    (out / (tag + ".request")).touch()
    reply = out / (tag + ".reply")
    while not reply.exists():
        if time.monotonic_ns() - start > 10**9 * 30:
            raise TimeoutError(f"missing host clock reply for {tag}")
        time.sleep(.0001)
    host = int(reply.read_text())
    stop = time.monotonic_ns()
    (out / (tag + ".clock")).write_text(f"{start} {host} {stop}\n")


def start(pid, out, tag):
    (ROOT / "tracing_on").write_text("0")
    (ROOT / "trace_clock").write_text("mono")
    (ROOT / "buffer_size_kb").write_text("8192")
    (ROOT / "trace").write_text("\n")
    tids = (os.getpid(), pid)
    (out / (tag + ".tids")).write_text(" ".join(map(str, tids)))
    for event, fields in (("sched_switch", ("prev_pid", "next_pid")), ("sched_wakeup", ("pid",))):
        root = ROOT / "events/sched" / event
        (root / "filter").write_text(" || ".join(f"{f} == {t}" for f in fields for t in tids))
        (root / "enable").write_text("1")
    clock_exchange(out, tag + "-start")
    (ROOT / "tracing_on").write_text("1")


def finish(out, tag):
    (ROOT / "tracing_on").write_text("0")
    clock_exchange(out, tag + "-stop")
    (out / (tag + ".sched")).write_bytes((ROOT / "trace").read_bytes())
    for stats in sorted(ROOT.glob("per_cpu/cpu*/stats")):
        (out / (tag + "." + stats.parent.name + ".stats")).write_bytes(stats.read_bytes())
