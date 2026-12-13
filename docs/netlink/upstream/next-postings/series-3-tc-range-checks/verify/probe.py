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
    # patch 1: tbf burst time from the 64-bit rate
    dict(description='positive: tbf, commit message command, burst 4 GiB at 40 Gbit', kind='qdisc', args='tbf rate 40gbit burst 4gb limit 10k', stock='burst 5000000320b', patched='burst 4Gb'),
    dict(description='positive: tbf, burst 5 GiB at 100 Gbit', kind='qdisc', args='tbf rate 100gbit burst 5gb limit 10k', stock='burst 15625000800b', patched='burst 5Gb'),
    dict(description='positive: tbf, ordinary rate and burst', kind='qdisc', args='tbf rate 1mbit burst 10k limit 10k', stock='burst 10Kb', patched=SAME),
    dict(description='positive: tbf, burst 5 GiB below 2^32 B/s was already right', kind='qdisc', args='tbf rate 30gbit burst 5gb limit 10k', stock='burst 5Gb', patched=SAME),
    dict(description='positive: tbf, burst under 4 GiB at 100 Gbit is unchanged', kind='qdisc', args='tbf rate 100gbit burst 1gb limit 10k', stock='burst 1024Mb', patched=SAME),
    dict(description='negative: tbf, burst too long for the rate is still refused', kind='qdisc', args='tbf rate 8bit burst 10k limit 100k', stock='rc=1 | tbf: burst out of range', patched=SAME),
    dict(description='boundary: tbf, burst 4 GiB - 1 at 100 Gbit (TCA_TBF_BURST still sent)', kind='qdisc', args='tbf rate 100gbit burst 4294967295 limit 10k', stock='burst 4Gb', patched=SAME),
    dict(description='boundary: tbf, burst 4 GiB at 100 Gbit', kind='qdisc', args='tbf rate 100gbit burst 4gb limit 10k', stock='burst 12500000800b', patched='burst 4Gb'),
    dict(description='boundary: tbf, burst 4 GiB at 2^32 - 1 B/s', kind='qdisc', args='tbf rate 34359738360bit burst 4gb limit 10k', stock='burst 4Gb', patched=SAME),
    dict(description='boundary: tbf, burst 4 GiB at 2^32 B/s', kind='qdisc', args='tbf rate 34359738368bit burst 4gb limit 10k', stock='burst 4Gb', patched=SAME),
    dict(description='boundary: tbf, burst 4 GiB at 2^33 B/s', kind='qdisc', args='tbf rate 68719476736bit burst 4gb limit 10k', stock='burst 8Gb', patched='burst 4Gb'),
    dict(description='corner: tbf, burst 5 GiB at 100 Gbit with a peakrate', kind='qdisc', args='tbf rate 100gbit burst 5gb peakrate 200gbit mtu 9000 limit 10k', stock='burst 15625000800b', patched='burst 5Gb'),
    # patch 2: probability of 1 and above
    dict(description='positive: red, ordinary probability', kind='qdisc', args='red %s probability 0.02' % RED, stock='probability 0.02 ', patched=SAME),
    dict(description='positive: red, commit message command, probability 1', kind='qdisc', args='red limit 400000 min 30000 max 90000 avpkt 1000 bandwidth 10mbit probability 1', stock='probability 0.915513 ', patched='probability 1 '),
    dict(description='positive: red, probability 1', kind='qdisc', args='red %s probability 1' % RED, stock='probability 0.624995 ', patched='probability 1 '),
    dict(description='positive: sfq, probability 1', kind='qdisc', args='sfq %s probability 1' % SFQ, stock='probability 0.610347 ', patched='probability 1 '),
    dict(description='positive: sfq, ordinary probability', kind='qdisc', args='sfq %s probability 0.02' % SFQ, stock='probability 0.02 ', patched=SAME),
    dict(description='positive: choke, probability 1', kind='qdisc', args='choke %s probability 1' % CHOKE, stock='probability 0.000762893 ', patched='probability 1 '),
    dict(description='positive: choke, ordinary probability', kind='qdisc', args='choke %s probability 0.02' % CHOKE, stock='probability 0.02 ', patched=SAME),
    dict(description='positive: gred, probability 1', kind='gred', args='gred %s probability 1' % GRED, stock='probability 0.624995 ', patched='probability 1 '),
    dict(description='positive: gred, ordinary probability', kind='gred', args='gred %s probability 0.02' % GRED, stock='probability 0.02 ', patched=SAME),
    dict(description='negative: red, probability is not a number', kind='qdisc', args='red %s probability x' % RED, stock='rc=1', patched=SAME),
    dict(description='negative: red, negative probability is still refused', kind='qdisc', args='red %s probability -0.25' % RED, stock='rc=1 | RED: failed to calculate probability.', patched=SAME),
    dict(description='boundary: red, just below 1', kind='qdisc', args='red %s probability 0.999' % RED, stock='probability 0.999 ', patched=SAME),
    dict(description='boundary: red, 1 - 2^-32', kind='qdisc', args='red %s probability 0.99999999976' % RED, stock='probability 1 ', patched=SAME),
    dict(description='boundary: red, probability 0', kind='qdisc', args='red %s probability 0' % RED, stock='rc=', patched=SAME),
    dict(description='corner: red, probability above 1 saturates', kind='qdisc', args='red %s probability 1.5' % RED, stock='probability 0.5 ', patched='probability 1 '),
    dict(description='corner: red, probability 2', kind='qdisc', args='red %s probability 2' % RED, stock='probability 0.249995 ', patched='probability 1 '),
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
