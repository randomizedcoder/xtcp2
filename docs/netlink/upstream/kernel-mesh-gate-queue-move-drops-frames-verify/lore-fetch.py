# fetch.py GROUP TSV OUTDIR: fetch full articles listed in TSV (first column = number).
import socket, sys, os
grp, tsv, out = sys.argv[1:4]; os.makedirs(out, exist_ok=True)
s = socket.create_connection(("nntp.lore.kernel.org", 119), timeout=120); f = s.makefile("rwb")
def cmd(c):
    f.write((c + "\r\n").encode()); f.flush(); return f.readline().decode("latin-1").strip()
f.readline(); cmd("GROUP " + grp); n = 0
for l in open(tsv):
    num = l.split("\t")[0]; p = f"{out}/{num}.eml"
    if os.path.exists(p): continue
    r = cmd("ARTICLE " + num)
    if not r.startswith("220"): continue
    buf = []
    while True:
        x = f.readline()
        if x in (b".\r\n", b".\n"): break
        buf.append(x[1:] if x.startswith(b"..") else x)
    open(p, "wb").write(b"".join(buf)); n += 1
print(grp, "fetched", n)
