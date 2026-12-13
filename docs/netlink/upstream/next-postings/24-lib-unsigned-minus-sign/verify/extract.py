import re,sys
s=open(sys.argv[1]).read()
out=['#include <stdlib.h>\n#include <string.h>\n#include <errno.h>\n#include <limits.h>\n#include <linux/types.h>\n']
for f in ['get_unsigned','get_u64','get_u32','get_u16','get_u8']:
    out.append(re.search(r'\nint %s\([^)]*\)\n\{.*?\n\}\n'%f, s, re.S).group(0))
sys.stdout.write(''.join(out))
