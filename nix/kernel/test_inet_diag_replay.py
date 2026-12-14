import gzip
from collections import Counter
from pathlib import Path
import tempfile
import unittest

from inet_diag_replay import above, delta, meter


class ReplayTests(unittest.TestCase):
    def test_windows(self):
        # Description, attempt, expected success count and expected error count.
        cases = [
            ("ends exactly at start", (8, 10, 0), (0, 0)),
            ("starts exactly at end", (20, 25, 0), (0, 0)),
            ("crosses start", (8, 11, 0), (1, 0)),
            ("covers whole window", (5, 25, 0), (1, 0)),
            ("failed inside", (11, 13, 111), (0, 1)),
        ]
        with tempfile.TemporaryDirectory() as directory:
            meter.OUT = Path(directory)
            for description, attempt, expected in cases:
                with self.subTest(description):
                    with gzip.open(meter.OUT / "raw.gz", "wb") as f:
                        f.write(meter.ATTEMPT.pack(*attempt))
                        f.write(meter.ATTEMPT.pack(30, 31, 0))
                    samples = [(Counter(), Counter())]
                    meter.measure(dict(start=0, trace="raw.gz"),
                                  dict(start_ns=0, polls=[dict(start_ns=10, wall_ns=10)]), samples)
                    self.assertEqual(tuple(c.total() for c in samples[0]), expected)

    def test_statistics(self):
        for description, actual, expected in [
            ("ties excluded", above(Counter({10: 4, 11: 1}), 10), 1),
            ("empty omission", delta(Counter(), Counter({1: 2})), None),
            ("single influential poll", delta(Counter({5: 10, 50: 1}), Counter({5: 12})), 45),
            ("influential poll omitted", delta(Counter({5: 10}), Counter({5: 10})), 0),
        ]:
            with self.subTest(description):
                self.assertEqual(actual, expected)


if __name__ == "__main__":
    unittest.main()
