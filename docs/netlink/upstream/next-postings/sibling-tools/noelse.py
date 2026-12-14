import re, subprocess, sys
repo = sys.argv[1]
files = subprocess.run(['git','-C',repo,'ls-tree','-r','--name-only','origin/main'],capture_output=True,text=True).stdout.split()
files = [f for f in files if f.endswith('.c') and not f.startswith(('include/uapi','testsuite'))]
loop_re = re.compile(r'while\s*\(\s*(argc\s*>\s*0|argc|NEXT_ARG_OK\(\)|--argc\s*>\s*0|argc\s*>\s*1)\s*\)\s*\{')
def match_brace(s, i):
    d = 0
    while i < len(s):
        c = s[i]
        if c == '{': d += 1
        elif c == '}':
            d -= 1
            if d == 0: return i
        i += 1
    return -1
def skip_stmt(s, i):
    # skip a statement starting at i (after an if(...) ), return index after it
    while s[i].isspace(): i += 1
    if s[i] == '{':
        return match_brace(s, i) + 1
    # single statement: to ';' at paren depth 0 (handle nested if crudely)
    d = 0
    while i < len(s):
        if s[i] == '(': d += 1
        elif s[i] == ')': d -= 1
        elif s[i] == ';' and d == 0: return i + 1
        i += 1
    return i
def paren_end(s, i):
    d = 0
    while i < len(s):
        if s[i] == '(': d += 1
        elif s[i] == ')':
            d -= 1
            if d == 0: return i
        i += 1
    return -1
for f in files:
    src = subprocess.run(['git','-C',repo,'show','origin/main:'+f],capture_output=True,text=True,errors='replace').stdout
    src2 = re.sub(r'/\*.*?\*/', lambda m: re.sub(r'[^\n]', ' ', m.group(0)), src, flags=re.S)
    for m in loop_re.finditer(src2):
        b = m.end() - 1
        e = match_brace(src2, b)
        body = src2[b+1:e]
        # find first top-level 'if (' in body that tests *argv
        i = 0; depth = 0; found = None
        while i < len(body):
            c = body[i]
            if c == '{': depth += 1
            elif c == '}': depth -= 1
            elif depth == 0 and body.startswith('if', i) and re.match(r'if\s*\(', body[i:]) and not body[i-1].isalnum() and body[i-1] != '_':
                pe = paren_end(body, body.index('(', i))
                cond = body[i:pe+1]
                if re.search(r'(strcmp|matches|strcasecmp|strncmp)\s*\(\s*\*argv', cond):
                    found = i; break
                i = skip_stmt(body, pe+1); continue
            i += 1
        if found is None: continue
        # walk the chain
        i = found; n = 0; has_else = False
        while True:
            pe = paren_end(body, body.index('(', i))
            i = skip_stmt(body, pe+1); n += 1
            mm = re.match(r'\s*else\s+if\s*\(', body[i:])
            if mm:
                i = i + body[i:].index('if'); continue
            if re.match(r'\s*else\b', body[i:]): has_else = True
            break
        if not has_else and n >= 2:
            line = src2.count('\n', 0, m.start()) + 1
            print(f'{f}:{line}: chain of {n} branches, no final else')
