# walk.py GROUP MAXARTICLES SUBJECT_REGEX OUT: XOVER a lore group over NNTP, keep rows whose subject matches.
import socket, sys, re
grp, maxn, rx, out = sys.argv[1], int(sys.argv[2]), re.compile(sys.argv[3], re.I), sys.argv[4]
s = socket.create_connection(("nntp.lore.kernel.org", 119), timeout=120); f = s.makefile("rwb")
def cmd(c):
    f.write((c + "\r\n").encode()); f.flush(); return f.readline().decode("latin-1").strip()
print(f.readline().decode().strip(), file=sys.stderr)
r = cmd("GROUP " + grp); print(r, file=sys.stderr)
_, n, lo, hi, _ = r.split()[:5]; lo, hi = int(lo), int(hi)
start = max(lo, hi - maxn + 1); kept = seen = 0; first = last = ""
with open(out, "w") as o:
    a = start
    while a <= hi:
        b = min(a + 19999, hi)
        r = cmd(f"XOVER {a}-{b}")
        if not r.startswith("224"): print("xover", r, file=sys.stderr); break
        while True:
            l = f.readline().decode("utf-8", "replace").rstrip("\r\n")
            if l == ".": break
            p = l.split("\t")
            if len(p) < 5: continue
            seen += 1
            if not first: first = p[3]
            last = p[3]
            if rx.search(p[1]):
                kept += 1; o.write("\t".join(p[:5]) + "\n")
        a = b + 1
print(f"{grp}: articles {start}-{hi} seen={seen} kept={kept} first_date={first} last_date={last}")
