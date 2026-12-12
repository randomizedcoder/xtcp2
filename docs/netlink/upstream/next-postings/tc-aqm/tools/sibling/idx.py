import re,subprocess
R='/home/das/Downloads/iproute2'
files=[f for f in subprocess.run(['git','-C',R,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split() if f.endswith('.c')]
asg=re.compile(r'\b(\w+)\s*=\s*(?:\([^)]*\))?\s*(rta_getattr_\w+|mnl_attr_get_u\w+)\(')
for f in files:
    lines=subprocess.run(['git','-C',R,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout.split('\n')
    start=None
    for i,l in enumerate(lines):
        if l.startswith('{'): start=i
        elif l.startswith('}') and start is not None:
            body=lines[start:i+1]
            for j,bl in enumerate(body):
                m=asg.search(bl)
                if not m: continue
                v=m.group(1)
                for k in range(j+1,len(body)):
                    if re.search(r'\w\s*\[\s*'+re.escape(v)+r'\s*(\]|[-+] *1 *\])',body[k]):
                        print(f'{f}:{start+k+1}: [{v}] {body[k].strip()}')
            start=None
