import re, subprocess, sys
repo = sys.argv[1]
files = subprocess.run(['git','-C',repo,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split()
files = [f for f in files if f.endswith('.c') and not f.startswith(('include/','testsuite'))]
call = re.compile(r'\b(fclose|close|free|closedir|pclose|rtnl_close|mnl_socket_close)\(\s*([A-Za-z_][\w.>\-\[\]]*)\s*\)')
for f in files:
    src = subprocess.run(['git','-C',repo,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout
    lines = src.split('\n')
    # split into functions: lines starting with '{' in col 0 to '}' in col 0
    i = 0
    while i < len(lines):
        if lines[i].startswith('{'):
            j = i
            while j < len(lines) and not lines[j].startswith('}'): j += 1
            body = lines[i:j]
            labels = {}
            for k, l in enumerate(body):
                m = re.match(r'^([A-Za-z_]\w*):\s*$', l)
                if m: labels[m.group(1)] = k
            for k, l in enumerate(body):
                for m in call.finditer(l):
                    fn, var = m.group(1), m.group(2)
                    # look ahead for goto L before any reassignment of var
                    for k2 in range(k+1, len(body)):
                        l2 = body[k2]
                        if re.search(r'(^|[^\w.>])' + re.escape(var) + r'\s*=[^=]', l2): break
                        if re.match(r'^[A-Za-z_]\w*:\s*$', l2): break
                        if re.search(r'\breturn\b', l2) and not re.search(r'\bif\b', body[k2-1]) and l2.startswith('\t') and not l2.startswith('\t\t'): break
                        g = re.search(r'\bgoto\s+(\w+)', l2)
                        if g and g.group(1) in labels and labels[g.group(1)] > k:
                            blk = body[labels[g.group(1)]:labels[g.group(1)]+12]
                            if any(re.search(r'\b' + fn + r'\(\s*' + re.escape(var) + r'\s*\)', b) for b in blk):
                                print(f'{f}:{i+k+1}: {fn}({var}) then goto {g.group(1)} at line {i+k2+1}')
                                break
            i = j
        i += 1
