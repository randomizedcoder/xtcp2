import re,subprocess,collections
K='/home/das/Downloads/linux'; R='/home/das/Downloads/iproute2'
W={'u8':1,'s8':1,'u16':2,'s16':2,'be16':2,'le16':2,'u32':4,'s32':4,'be32':4,'le32':4,'in_addr':4,'u64':8,'s64':8,'be64':8,'le64':8,'u64_64bit':8,'sint':0,'uint':0,'msecs':8,'flag':-1}
out=subprocess.run(['git','-C',K,'grep','-hoE',r'nla_put_(u8|s8|u16|s16|be16|le16|u32|s32|be32|le32|u64|s64|be64|u64_64bit|uint|sint|msecs|in_addr)\(\s*\w+,\s*[A-Z][A-Z0-9_]+','--','net','drivers/net','include','kernel','block','fs','lib'],capture_output=True,text=True).stdout
kw=collections.defaultdict(set)
for l in out.split('\n'):
    m=re.match(r'nla_put_(\w+?)\(\s*\w+,\s*([A-Z][A-Z0-9_]+)',l)
    if m: kw[m.group(2)].add(m.group(1))
out=subprocess.run(['git','-C',R,'grep','-nE',r'(rta_getattr_|mnl_attr_get_)(u8|s8|u16|s16|be16|u32|s32|be32|u64|s64|be64|uint|sint)\(\s*\w+\[[A-Z][A-Z0-9_]+\]','origin/main','--','*.c','*.h',':!include/uapi'],capture_output=True,text=True).stdout
n=0
for l in out.split('\n'):
    for m in re.finditer(r'(rta_getattr_|mnl_attr_get_)(\w+?)\(\s*\w+\[([A-Z][A-Z0-9_]+)\]',l):
        n+=1
        t,a=m.group(2),m.group(3)
        if a not in kw: continue
        ks={W[k] for k in kw[a]}
        if W[t]==0 or 0 in ks: continue
        if W[t] not in ks:
            print(l.split(':',1)[1].split(':')[0]+':'+l.split(':')[2], a, 'tool:',t,'kernel:',sorted(kw[a]))
print('reads examined',n)
