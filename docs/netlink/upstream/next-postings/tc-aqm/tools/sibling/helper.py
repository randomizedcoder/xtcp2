import re,subprocess
R='/home/das/Downloads/iproute2'
files=[f for f in subprocess.run(['git','-C',R,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split() if f.endswith('.c') and not f.startswith(('include/uapi','testsuite','examples'))]
for f in files:
    src=subprocess.run(['git','-C',R,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout
    lines=src.split('\n'); start=None; helpers=[]
    for i,l in enumerate(lines):
        if l.startswith('{'): start=i
        elif l.startswith('}') and start is not None:
            hdr=' '.join(lines[max(0,start-3):start]); body='\n'.join(lines[start:i])
            m=re.search(r'(\w+)\s*\([^()]*\)\s*$',hdr.strip())
            if m and re.search(r'^\s*(static\s+)?(inline\s+)?(const\s+)?char\s*\*\s*\w+\s*\(', ' '.join(lines[max(0,start-2):start])) and re.search(r'fprintf\(stderr|perror|pr_warn|pr_err',body):
                helpers.append((m.group(1),start))
            start=None
    for h,ln in helpers:
        calls=[i+1 for i,l in enumerate(lines) if re.search(r'\b'+h+r'\(',l) and i!=ln-1]
        print(f,h,'defined ~',ln,'call lines',calls[:12])
