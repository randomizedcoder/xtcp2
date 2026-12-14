import re,subprocess,sys
R='/home/das/Downloads/iproute2'
files=subprocess.run(['git','-C',R,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split()
files=[f for f in files if f.endswith('.c') and not f.startswith('include/uapi')]
use=re.compile(r'(RTA_DATA|RTA_PAYLOAD|rta_getattr_\w+|rta_getattr_str|parse_rtattr_nested\(\w+, *\w+|mnl_attr_get_\w+)\(\s*((\w+)\[([A-Z][A-Z0-9_]+)\])')
tot=0
for f in files:
    src=subprocess.run(['git','-C',R,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout
    lines=src.split('\n')
    # split into functions by lines starting with '{' at col 0 .. '}' at col 0
    start=None
    for i,l in enumerate(lines):
        if l.startswith('{'): start=i
        elif l.startswith('}') and start is not None:
            body=lines[start:i+1]; text='\n'.join(body)
            seen=set()
            for j,bl in enumerate(body):
                for m in use.finditer(bl):
                    arr,name=m.group(3),m.group(4)
                    ref=re.escape(arr+'['+name+']')
                    pre='\n'.join(body[:j+1])
                    chk=re.search(r'(!\s*'+ref+r'|'+ref+r'\s*(==|!=)\s*NULL|(if|while)\s*\(\s*'+ref+r'\s*(\)|&&|\|\|)|(&&|\|\|)\s*'+ref+r'\s*(\)|&&|\|\||$)|'+ref+r'\s*(\?|&&|\|\|))',pre,re.M)
                    if not chk and (arr,name) not in seen:
                        seen.add((arr,name)); tot+=1
                        print(f'{f}:{start+j+1}: {bl.strip()}')
            start=None
print('TOTAL',tot,file=sys.stderr)
