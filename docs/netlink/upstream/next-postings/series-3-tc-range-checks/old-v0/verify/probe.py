#!/usr/bin/env python3
"""probe.py STOCK PATCHED STOCK_UBSAN PATCHED_UBSAN

Run inside `unshare -rn`. Each row is added with every tree's tc on lo; the
result is "rc=N | first error line | show line". `stock` and `patched` are
substrings expected in that result for the plain builds. The sanitizer trees
only report the number of runtime errors; PATCHED_UBSAN must report none.
"""
import re
import subprocess
import sys

RED = 'limit 100k min 10k max 30k avpkt 1000 burst 20'
REQ = 'limit 100k min 30k max 30k avpkt 1000 burst 40'
SFQ = 'redflowlimit 100000 min 10000 max 30000 avpkt 1000 burst 20'
CHOKE = 'limit 1000 bandwidth 10mbit min 100 max 300 avpkt 1000 burst 200'
GRED = 'limit 100k min 10k max 30k avpkt 1000 burst 20 vq 1'
GREQ = 'limit 100k min 30k max 30k avpkt 1000 burst 40 vq 1'
SAME = None  # patched expectation equals stock

ROWS = [
    # tbf latency (patch 1)
    dict(description='tbf: ordinary latency is unchanged', kind='qdisc', args='tbf rate 1mbit burst 10k latency 50ms', stock='lat 50ms', patched=SAME),
    dict(description='tbf: largest limit that fits (4.0e9) is still accepted', kind='qdisc', args='tbf rate 4gbit burst 10k latency 8s', stock='lat 8s', patched=SAME),
    dict(description='tbf: limit 4.5e9 does not fit', kind='qdisc', args='tbf rate 4gbit burst 10k latency 9s', stock='lat 410ms', patched='rc=1 | tbf: latency out of range'),
    dict(description='tbf: commit message command, 12.5 GB', kind='qdisc', args='tbf rate 100gbit burst 10k latency 1s', stock='lat 313ms', patched='rc=1 | tbf: latency out of range'),
    dict(description='tbf: the smaller of the rate and peakrate limits is used, and it fits', kind='qdisc', args='tbf rate 1gbit burst 10k peakrate 100gbit mtu 1500 latency 1s', stock='lat 1e+03ms', patched=SAME),
    dict(description='tbf: explicit limit is not affected', kind='qdisc', args='tbf rate 100gbit burst 10k limit 10k', stock='rc=0', patched=SAME),
    # tbf burst (patch 2)
    dict(description='tbf: commit message command, burst 5 GiB at 100 Gbit', kind='qdisc', args='tbf rate 100gbit burst 5gb limit 10k', stock='burst 15625000800b', patched='burst 5Gb'),
    dict(description='tbf: burst 5 GiB below 2^32 B/s was already right', kind='qdisc', args='tbf rate 30gbit burst 5gb limit 10k', stock='burst 5Gb', patched=SAME),
    dict(description='tbf: burst under 4 GiB at 100 Gbit is unchanged', kind='qdisc', args='tbf rate 100gbit burst 1gb limit 10k', stock='burst 1024Mb', patched=SAME),
    dict(description='tbf: burst too long for the rate is still refused', kind='qdisc', args='tbf rate 8bit burst 10k limit 100k', stock='rc=1 | tbf: burst out of range', patched=SAME),
    # tbf lat print (patch 3)
    dict(description='tbf: commit message command, latency 8307 s', kind='qdisc', args='tbf rate 1kbit burst 10k limit 1mb', stock='lat 4.01e+03s', patched='lat 8.31e+03s'),
    dict(description='tbf: latency 4014 s, below 4294 s, is unchanged', kind='qdisc', args='tbf rate 1kbit burst 10k limit 500k', stock='lat 4.01e+03s', patched=SAME),
    dict(description='tbf: zero latency is unchanged', kind='qdisc', args='tbf rate 1mbit burst 10k limit 10k', stock='lat 0us', patched=SAME),
    # probability of 1 and above (patch 4)
    dict(description='red: ordinary probability', kind='qdisc', args='red %s probability 0.02' % RED, stock='probability 0.02 ', patched=SAME),
    dict(description='red: just below 1', kind='qdisc', args='red %s probability 0.999' % RED, stock='probability 0.999 ', patched=SAME),
    dict(description='red: probability 1', kind='qdisc', args='red %s probability 1' % RED, stock='probability 0.624995 ', patched='probability 1 '),
    dict(description='red: probability above 1', kind='qdisc', args='red %s probability 1.5' % RED, stock='probability 0.5 ', patched='probability 1 '),
    dict(description='red: commit message command', kind='qdisc', args='red limit 400000 min 30000 max 90000 avpkt 1000 bandwidth 10mbit probability 1', stock='probability 0.915513 ', patched='probability 1 '),
    dict(description='sfq: probability 1', kind='qdisc', args='sfq %s probability 1' % SFQ, stock='probability 0.610347 ', patched='probability 1 '),
    dict(description='sfq: ordinary probability', kind='qdisc', args='sfq %s probability 0.02' % SFQ, stock='probability 0.02 ', patched=SAME),
    dict(description='choke: probability 1', kind='qdisc', args='choke %s probability 1' % CHOKE, stock='probability 0.000762893 ', patched='probability 1 '),
    dict(description='choke: ordinary probability', kind='qdisc', args='choke %s probability 0.02' % CHOKE, stock='probability 0.02 ', patched=SAME),
    dict(description='gred: probability 1', kind='gred', args='gred %s probability 1' % GRED, stock='probability 0.624995 ', patched='probability 1 '),
    dict(description='gred: ordinary probability', kind='gred', args='gred %s probability 0.02' % GRED, stock='probability 0.02 ', patched=SAME),
    # negative or NaN probability (patch 5)
    dict(description='red: negative, min != max, already refused', kind='qdisc', args='red %s probability -0.25' % RED, stock='rc=1 | RED: failed to calculate probability.', patched=SAME),
    dict(description='red: nan, min != max, already refused', kind='qdisc', args='red %s probability nan' % RED, stock='rc=1 | RED: failed to calculate probability.', patched=SAME),
    dict(description='red: min == max, ordinary probability is unchanged', kind='qdisc', args='red %s probability 0.5' % REQ, stock='probability 0.5 ', patched=SAME),
    dict(description='red: min == max, zero is unchanged', kind='qdisc', args='red %s probability 0' % REQ, stock='rc=0', patched=SAME),
    dict(description='red: commit message command, min == max, negative', kind='qdisc', args='red %s probability -0.25' % REQ, stock='probability 0.75 ', patched='rc=1 | RED: failed to calculate probability.'),
    dict(description='red: min == max, nan', kind='qdisc', args='red %s probability nan' % REQ, stock='probability 1 ', patched='rc=1 | RED: failed to calculate probability.'),
    dict(description='gred: min == max, negative', kind='gred', args='gred %s probability -0.25' % GREQ, stock='probability 0.75 ', patched='rc=1 | GRED: failed to calculate probability.'),
    # hfsc rate 0 (patch 6)
    dict(description='hfsc: commit message command, rate 0', kind='hfsc', args='rt rate 0', stock='rc=136', patched='rc=1 | HFSC: Service Curve has two zero slopes'),
    dict(description='hfsc: commit message command, umax 0 dmax 10ms rate 0', kind='hfsc', args='rt umax 0 dmax 10ms rate 0', stock='rc=136', patched='rc=1 | HFSC: Service Curve has two zero slopes'),
    dict(description='hfsc: rate 1bit rounds to 0', kind='hfsc', args='sc rate 1bit', stock='rc=136', patched='rc=1 | HFSC: Service Curve has two zero slopes'),
    dict(description='hfsc: concave with rate 0 is unchanged', kind='hfsc', args='sc umax 1500b dmax 10ms rate 0bit', stock='m1 1200Kbit d 10ms m2 0bit', patched=SAME),
    # hfsc convex d (patch 7)
    dict(description='hfsc: umax 4096 B, product fits 32 bits, unchanged', kind='hfsc', args='sc umax 4kb dmax 100ms rate 1mbit', stock='m1 0bit d 67.2ms m2 1Mbit', patched=SAME),
    dict(description='hfsc: umax 10240 B, product wraps', kind='hfsc', args='sc umax 10kb dmax 100ms rate 1mbit', stock='m1 0bit d 86.8ms m2 1Mbit', patched='m1 0bit d 18.1ms m2 1Mbit'),
    dict(description='hfsc: commit message command', kind='hfsc', args='rt umax 5000 dmax 100ms rate 100mbit', stock='d 99.9ms', patched='d 99.6ms'),
    dict(description='hfsc: plain rate curve is unchanged', kind='hfsc', args='sc rate 1mbit', stock='m1 0bit d 0us m2 1Mbit', patched=SAME),
    # hfsc concave m1 (patch 8)
    dict(description='hfsc: ordinary concave curve is unchanged', kind='hfsc', args='sc umax 1500b dmax 10ms rate 1mbit', stock='m1 1200Kbit d 10ms m2 1Mbit', patched=SAME),
    dict(description='hfsc: m1 4.294e9 B/s, just fits', kind='hfsc', args='sc umax 4294b dmax 1us rate 1mbit', stock='m1 34352Mbit d 1us', patched=SAME),
    dict(description='hfsc: m1 4.295e9 B/s, just too large', kind='hfsc', args='sc umax 4295b dmax 1us rate 1mbit', stock='m1 261632bit d 1us', patched='rc=1 | HFSC: umax/dmax is too large.'),
    dict(description='hfsc: commit message command, 1e11 B/s', kind='hfsc', args='rt umax 100000 dmax 1us rate 1mbit', stock='m1 9726Mbit', patched='rc=1 | HFSC: umax/dmax is too large.'),
]

NOISE = re.compile(r'runtime error|set bandwidth|set burst|^\s*$|^\s*[0-9a-f ]*\^|^\s+\d+ \|')


def sh(cmd):
    r = subprocess.run(cmd, shell=True, capture_output=True, text=True, errors='replace')
    return r.returncode, r.stdout + r.stderr


def run(tree, row):
    tc = tree + '/tc/tc'
    kind, args = row['kind'], row['args']
    if kind == 'qdisc':
        rc, out = sh('%s qdisc add dev lo root %s' % (tc, args))
        show = 'qdisc show dev lo'
    elif kind == 'gred':
        sh('%s qdisc add dev lo root gred setup vqs 2 default 0' % tc)
        rc, out = sh('%s qdisc change dev lo root %s' % (tc, args))
        show = 'qdisc show dev lo'
    else:
        sh('%s qdisc add dev lo root handle 1: hfsc default 1' % tc)
        rc, out = sh('%s class add dev lo parent 1: classid 1:5 hfsc %s' % (tc, args))
        show = 'class show dev lo classid 1:5'
    if rc < 0:
        rc = 128 - rc
    ub = out.count('runtime error')
    msg = [l for l in out.split('\n') if not NOISE.search(l)]
    res = 'rc=%d | %s' % (rc, msg[0].strip() if msg else '')
    if rc == 0:
        _, s = sh('%s -d %s' % (tc, show))
        ub += s.count('runtime error')
        s = ' '.join(l.strip() for l in s.split('\n') if not NOISE.search(l))
        if kind == 'gred':
            s = s[s.find('vq 1 '):]
        res += ' | ' + s + ' '
    sh('%s qdisc del dev lo root' % tc)
    return res, ub


def main():
    stock, pat, ustock, upat = sys.argv[1:5]
    sh(pat + '/ip/ip link set lo up')
    bad = 0
    for i, row in enumerate(ROWS, 1):
        want_p = row['stock'] if row['patched'] is SAME else row['patched']
        rs, _ = run(stock, row)
        rp, _ = run(pat, row)
        _, us = run(ustock, row)
        rup, up = run(upat, row)
        ok_s = row['stock'] in rs
        ok_p = want_p in rp and want_p in rup
        ok_u = up == 0
        bad += not (ok_s and ok_p and ok_u)
        print('%2d %s' % (i, row['description']))
        print('   cmd      %s: %s' % (row['kind'], row['args']))
        print('   stock    %-4s %s' % ('ok' if ok_s else 'FAIL', rs))
        print('   patched  %-4s %s' % ('ok' if ok_p else 'FAIL', rp))
        print('   sanitizer reports: stock %d, patched %d%s' % (us, up, '' if ok_u else '  FAIL'))
    print('rows %d, failed %d' % (len(ROWS), bad))
    return 1 if bad else 0


if __name__ == '__main__':
    sys.exit(main())
