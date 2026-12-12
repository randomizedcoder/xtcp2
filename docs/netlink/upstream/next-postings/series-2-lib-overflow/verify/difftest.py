#!/usr/bin/env python3
"""Differential test of the lib parsers against an independent model.

  difftest.py gen > inputs.tsv
  difftest.py check inputs.tsv stock.out patched.out   (outputs of ./dump < inputs.tsv)

The model is written from the documented units, not from the C code: scale the
number, then accept only if the result fits the type (truncating; rtt rounds up).
check: the patched build must agree with the model on every row; rows where
stock disagrees with the model are counted by kind. Exit status 0 only if the
patched build agrees everywhere.
"""
import math
import random
import re
import struct
import sys

U32, U64, S63 = 2**32, 2**64, 2**63
SENT = 0x5A5A5A5A

RATE = {'': 1., 'bit': 1., 'kbit': 1e3, 'mbit': 1e6, 'gbit': 1e9, 'tbit': 1e12,
        'kibit': 1024., 'mibit': 1024.**2, 'gibit': 1024.**3, 'tibit': 1024.**4,
        'bps': 8., 'kbps': 8e3, 'mbps': 8e6, 'gbps': 8e9, 'tbps': 8e12,
        'kibps': 8 * 1024., 'mibps': 8 * 1024.**2, 'gibps': 8 * 1024.**3, 'tibps': 8 * 1024.**4}
SIZE = {'': 1, 'b': 1, 'k': 1024, 'kb': 1024, 'm': 1024**2, 'mb': 1024**2, 'g': 1024**3,
        'gb': 1024**3, 'kbit': 128, 'mbit': 131072, 'gbit': 134217728}
TIME = {'': 1, 's': 10**6, 'sec': 10**6, 'secs': 10**6, 'ms': 1000, 'msec': 1000,
        'msecs': 1000, 'us': 1, 'usec': 1, 'usecs': 1}
TIME64 = {'s': 10**9, 'sec': 10**9, 'secs': 10**9, 'ms': 10**6, 'msec': 10**6, 'msecs': 10**6,
          'us': 1000, 'usec': 1000, 'usecs': 1000, 'ns': 1, 'nsec': 1, 'nsecs': 1, '': 1}
RTT = {'': 1, 's': 1000, 'sec': 1000, 'secs': 1000, 'ms': 1, 'msec': 1, 'msecs': 1}
UNITS = {'RATE': RATE, 'RATE64': RATE, 'SIZE': SIZE, 'SIZE64': SIZE, 'TIME': TIME,
         'TIME64': TIME64, 'RTT': RTT}
# result units per input unit, and the first value that does not fit
LIMIT = {'RATE': U32, 'RATE64': U64, 'SIZE': U32, 'SIZE64': U64, 'TIME': U32, 'TIME64': S63,
         'RTT': U32}

NUM = re.compile(r'[+-]?(inf(inity)?|nan|(\d+\.?\d*|\.\d+)(e[+-]?\d+)?)', re.I)


def split(s):
    """strtod-like split of the decimal forms the generator emits: (float|None, rest)."""
    m = NUM.match(s)
    if not m:
        return None, s
    return float(m.group(0)), s[m.end():]


def model(fn, s):
    """Return ('acc', value) or ('rej', None)."""
    rej = ('rej', None)
    units = UNITS[fn]
    if fn == 'RTT' and '.' not in s:
        m = re.match(r'([+-]?)(\d+)', s)	# strtoul: integer only
        if not m:
            return rej
        n = int(m.group(2))
        if n >= U64:
            return rej
        if m.group(1) == '-':
            n = (U64 - n) % U64		# strtoul negates in unsigned long
        v, rest = float(n), s[m.end():]
    else:
        v, rest = split(s)
        if v is None:
            return rej
        if v < 0:
            return rej
        if math.isinf(v) and not re.match(r'[+-]?inf', s, re.I):
            return rej			# decimal too large for a double
    if rest.lower() not in units or (rest and not rest.isalpha()):
        return rej
    t = v * units[rest.lower()]
    if fn in ('RATE', 'RATE64'):
        t = t / 8
    if math.isnan(t) or math.isinf(t):
        return rej
    if fn == 'RTT':
        n = math.ceil(t)
        return ('acc', n) if t <= U32 - 1 else rej
    n = math.floor(t)
    if n >= LIMIT[fn]:
        return rej
    if fn == 'SIZE' and n >= U32:
        return rej
    return 'acc', n


def near(x, k=3):
    out = [x]
    lo = hi = x
    for _ in range(k):
        lo = math.nextafter(lo, -math.inf)
        hi = math.nextafter(hi, math.inf)
        out += [lo, hi]
    return out


def gen():
    random.seed(20261202)
    rows = set()
    special = ['0', '0.0', '-0', '-0.0', '-1', '-0.5', '1', '1.5', '.5', '5.', '1e-320', '1e308',
               '1e999', 'inf', 'INF', 'infinity', 'nan', 'NaN', '-nan', '', 'abc', '.', '1e',
               'nan.', 'nan.5', '-1.5', '18446744073709551615', '18446744073709551616',
               '99999999999999999999999', '1e30', '1e19', '1e20', '4.2e9', '4.3e9']
    for fn, units in UNITS.items():
        us = sorted(units)
        for u in us:
            f = units[u] / (8. if fn.startswith('RATE') else 1.)
            for s in special:
                rows.add((fn, s + u))
            for lim in {LIMIT[fn], LIMIT[fn] - 1, U32, U32 - 1, 2**31, S63, U64, U32 // 8, U32 // 4}:
                for d in (-1, -.5, 0, .5, 1):
                    for x in near((lim + d) / f):
                        if x >= 0 and math.isfinite(x):
                            rows.add((fn, repr(x) + u))
                if f == 1:
                    for d in (-2, -1, 0, 1, 2):
                        rows.add((fn, str(lim + d) + u))
                    rows.add((fn, '%d.5%s' % (lim - 1, u)))
                    rows.add((fn, '%d.5%s' % (lim, u)))
            for _ in range(60):
                x = 10 ** random.uniform(-3, 26)
                rows.add((fn, repr(x) + u))
                rows.add((fn, str(int(x)) + u))
            rows.add((fn, '1' + u.upper()))
        for bad in ('1x', '1 s', '1ss', '1kk', '1e3q', '1,5'):
            rows.add((fn, bad))
    for fn, s in sorted(rows):
        if '\t' not in s and '\n' not in s:
            print('%s\t%s' % (fn, s))


def load(p):
    d = {}
    for line in open(p):
        fn, s, rc, val = line.rstrip('\n').split('\t')
        d[(fn, s)] = (rc, val)
    return d


def check(inputs, stock_p, pat_p):
    stock, pat = load(stock_p), load(pat_p)
    n = bad = 0
    kinds = {}
    for line in open(inputs):
        fn, s = line.rstrip('\n').split('\t')
        n += 1
        rc, val = model(fn, s)
        want = (rc, str(val) if rc == 'acc' else '-')
        if pat.get((fn, s)) != want:
            bad += 1
            print('PATCHED differs from model: %s %r model=%s patched=%s' % (fn, s, want, pat.get((fn, s))))
        got = stock.get((fn, s))
        if got != want:
            if got and got[0] == 'acc' and rc == 'rej':
                k = 'stock accepts a value that does not fit (%s)' % fn
            elif got and got[1] == 'CLOBBERED':
                k = 'stock writes the result on failure (%s)' % fn
            else:
                k = 'other: %s model=%s stock=%s' % (fn, want, got)
            kinds[k] = kinds.get(k, 0) + 1
        elif got[0] == 'acc' and pat.get((fn, s)) != got:
            bad += 1
            print('REGRESSION: %s %r stock=%s patched=%s' % (fn, s, got, pat.get((fn, s))))
    print('%d rows; patched differs from the model on %d' % (n, bad))
    print('stock differs from the model on %d:' % sum(kinds.values()))
    for k in sorted(kinds):
        print('  %5d  %s' % (kinds[k], k))
    return 1 if bad else 0


if __name__ == '__main__':
    if sys.argv[1] == 'gen':
        gen()
    else:
        sys.exit(check(*sys.argv[2:5]))
