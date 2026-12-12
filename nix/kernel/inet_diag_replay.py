"""Replay the three retained tenant boots, verifying each result before publishing TSVs."""
import argparse
from collections import Counter
import csv
import hashlib
import json
from pathlib import Path
import tempfile

import inet_diag_tenant as meter


def percentile(hist):
    return meter.quantile(hist, .99)


def delta(active, idle):
    if active and idle:
        return percentile(active) - percentile(idle)


def above(hist, threshold):
    return sum(count for latency, count in hist.items() if latency > threshold)


def analyze(raw, evidence, output):
    with (output / "per-poll.tsv").open("w") as pf, (output / "leave-one-out.tsv").open("w") as lf:
        polls = csv.writer(pf, delimiter="\t", lineterminator="\n")
        omissions = csv.writer(lf, delimiter="\t", lineterminator="\n")
        polls.writerow("boot fixture reference arm poll threshold_ns successes errors above fraction".split())
        omissions.writerow("boot fixture reference omitted_poll full_delta_ns remaining_delta_ns".split())
        for boot in range(3):
            saved = evidence / f"boot-{boot}"
            (manifest,) = (raw / saved.name).rglob("shared-0-global.bin.gz")
            meter.OUT = manifest.parent
            with (saved / "verified.tsv").open() as f:
                rows = list(csv.DictReader(f, delimiter="\t"))
            lines = (saved / "traces.sha256").read_text().splitlines()
            required = {f"{fixture}-0-{arm}.bin.gz" for fixture in ("shared", "private", "listeners")
                        for arm in ("local", "global", "idle")}
            if {line.split()[1] for line in lines} != required or len(lines) != len(required):
                raise ValueError(f"incomplete three-fixture trace manifest: {saved}")
            for line in lines:
                digest, name = line.split()
                with (meter.OUT / name).open("rb") as trace:
                    if hashlib.file_digest(trace, "sha256").hexdigest() != digest:
                        raise ValueError(f"checksum mismatch: {trace.name}")
            for fixture in ("shared", "private", "listeners"):
                for mode in ("global", "local"):
                    active = json.loads((saved / f"{fixture}-0-{mode}.json").read_text())
                    ref = dict(start_ns=active["start"], polls=active["polls"])
                    groups = {}
                    totals = {}
                    for arm in (mode, "idle"):
                        (row,) = [r for r in rows if (r["fixture"], r["reference"], r["arm"]) == (fixture, mode, arm)]
                        block = json.loads((saved / f"{fixture}-0-{arm}.json").read_text())
                        if block["trace"] != f"{fixture}-0-{arm}.bin.gz":
                            raise ValueError(f"unverified trace name in metadata: {block['trace']}")
                        samples = [(Counter(), Counter()) for _ in ref["polls"]]
                        full, during, errors = meter.measure(block, ref, samples)
                        assert len(samples) == int(row["intervals"]) == 10
                        assert sum((s for s, _ in samples), Counter()) == during
                        assert (full.total(), during.total(), errors) == tuple(int(row[k]) for k in ("connections", "overlap", "errors"))
                        for hist, prefix in ((full, ""), (during, "overlap_")):
                            for pct in (50, 99):
                                assert meter.quantile(hist, pct/100)/1000 == float(row[f"{prefix}p{pct}_us"])
                        groups[arm], totals[arm] = samples, during
                    threshold = percentile(totals["idle"])
                    key = (boot, fixture, mode)
                    for arm, samples in groups.items():
                        for i, (hist, failures) in enumerate(samples, 1):
                            count = above(hist, threshold)
                            polls.writerow((*key, arm, i, threshold, hist.total(), failures.total(), count,
                                            count / hist.total() if hist else ""))
                    changes = []
                    full_delta = delta(totals[mode], totals["idle"])
                    for i, ((a, _), (b, _)) in enumerate(zip(groups[mode], groups["idle"]), 1):
                        remaining = delta(totals[mode] - a, totals["idle"] - b)
                        omissions.writerow((*key, i, full_delta, remaining))
                        if remaining is not None:
                            changes.append((i, remaining))
                    yield (*key, full_delta, len(changes),
                           min((v for _, v in changes), default=None),
                           max((v for _, v in changes), default=None),
                           max(changes, key=lambda pair: abs(pair[1] - full_delta))[0] if changes else None)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("evidence", "raw", "output"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    args.output.parent.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory(dir=args.output.parent) as tmp:
        stage = Path(tmp) / "verified"
        stage.mkdir()
        with (stage / "sensitivity.tsv").open("w") as f:
            writer = csv.writer(f, delimiter="\t", lineterminator="\n")
            writer.writerow("boot fixture reference full_delta_ns valid_omissions min_ns max_ns most_influential_poll".split())
            writer.writerows(analyze(args.raw, args.evidence, stage))
        stage.rename(args.output)
