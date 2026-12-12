import re,subprocess,collections
R='/home/das/Downloads/iproute2'
files=[f for f in subprocess.run(['git','-C',R,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split() if f.endswith('.c') and f.startswith('tc/')]
cnt=collections.Counter(); ex=[]
for f in files:
    lines=subprocess.run(['git','-C',R,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout.split('\n')
    start=None
    for i,l in enumerate(lines):
        if l.startswith('{'): start=i
        elif l.startswith('}') and start is not None:
            hdr=' '.join(lines[max(0,start-3):start])
            m=re.search(r'(\w+)\s*\(',hdr)
            name=m.group(1) if m else ''
            if re.search(r'print|dump|show|xstats',hdr) and 'usage' not in hdr and 'explain' not in hdr:
                stmt=''
                for j in range(start,i):
                    stmt+=lines[j]+'\n'
                    if lines[j].rstrip().endswith((';','{','}')):
                        if '\\n' in stmt and 'stderr' not in stmt and re.search(r'print_\w+\(|fprintf\(|printf\(',stmt):
                            cnt[f]+=1; ex.append(f'{f}:{j+1}: {" ".join(stmt.split())[:110]}')
                        stmt=''
            start=None
for f in sorted(cnt): print(cnt[f],f)
print('TOTAL',sum(cnt.values()))
print('\n'.join(e for e in ex if '/q_' in e))
