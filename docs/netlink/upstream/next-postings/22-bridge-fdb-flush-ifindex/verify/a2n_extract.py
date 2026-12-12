#!/usr/bin/env python3
"""a2n_extract.py TREE : print ll_idx_a2n() from TREE/lib/ll_map.c, for a2n_test.c."""
import sys
s = open(sys.argv[1] + "/lib/ll_map.c").read()
i = s.index("static unsigned int ll_idx_a2n(")
print(s[i:s.index("\n}\n", i) + 3])
