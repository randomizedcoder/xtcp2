import re,subprocess,collections
R='/home/das/Downloads/iproute2'
files=[f for f in subprocess.run(['git','-C',R,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split() if f.endswith('.c')]
use=re.compile(r'rta_getattr_(u8|s8|u16|s16|be16|u32|s32|be32|u64|s64|be64)\(\s*((\w+)\[([A-Z][A-Z0-9_]+)\])')
tot=collections.Counter(); bad=collections.Counter(); ex=[]
for f in files:
    lines=subprocess.run(['git','-C',R,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout.split('\n')
    start=None
    for i,l in enumerate(lines):
        if l.startswith('{'): start=i
        elif l.startswith('}') and start is not None:
            body=lines[start:i+1]; text='\n'.join(body)
            for j,bl in enumerate(body):
                for m in use.finditer(bl):
                    d=f.split('/')[0] if not f.startswith('tc/q_') else 'tc/q_*'
                    tot[d]+=1
                    if 'RTA_PAYLOAD('+m.group(2)+')' not in text and 'RTA_PAYLOAD(\n' not in text:
                        bad[d]+=1; ex.append(f'{f}:{start+j+1}')
            start=None
for d in sorted(tot): print(d,'reads',tot[d],'no RTA_PAYLOAD check in function',bad[d])
print('ALL',sum(tot.values()),sum(bad.values()))
import collections as c
cc=c.Counter(e.split(':')[0] for e in ex if e.startswith('tc/q_'))
print(sorted(cc.items()))
