#!/usr/bin/env bash
# probe.sh TC: run every row in a fresh user+net namespace. Row: description | expected | classes (parent>id) | tc flags | shows per batch
# expected is for the patched build: rc, and no sanitizer or glibc report.
tc=$1; fail=0
row() {
  local desc=$1 expected=$2 classes=$3 flags=$4 shows=$5 out rc got
  out=$(T=$tc C=$classes F=$flags N=$shows ASAN_OPTIONS=detect_leaks=0 unshare -rn bash -c '
    ip link add d1 type dummy && $T qdisc add dev d1 root handle 1: htb || exit 99
    for c in $C; do $T class add dev d1 parent ${c%%>*} classid ${c##*>} htb rate 1mbit || exit 98; done
    if [ "$N" = 0 ]; then $T $F class show dev d1; else
      for i in $(seq "$N"); do echo "class show dev d1"; done | $T $F -batch -; fi' 2>&1); rc=$?
  got="rc $rc"
  grep -qE 'heap-use-after-free|double.free|runtime error|AddressSanitizer' <<<"$out" && got+=", $(grep -oE 'heap-use-after-free|double.free|runtime error' <<<"$out" | head -1)"
  local st=ok; [ "$got" = "$expected" ] || { st=FAIL; fail=$((fail+1)); }
  printf '%-4s %-46s expected [%s] got [%s]\n' "$st" "$desc" "$expected" "$got"
  [ -n "${SHOW:-}" ] && sed 's/^/     /; s/$/$/' <<<"$out"
}
three='1:>1:1 1:1>1:2 1:2>1:3'
row 'no classes'                          'rc 0' ''                                   '-g'    0
row 'one class'                           'rc 0' '1:>1:1'                             '-g'    0
row 'patch 1 command: 1:1 > 1:2 > 1:3'    'rc 0' "$three"                             '-g'    0
row 'two roots, children under each'      'rc 0' "$three 1:>1:10 1:10>1:11 1:10>1:12" '-g'    0
row 'three levels, with statistics'       'rc 0' "$three"                             '-g -s' 0
row 'no -g (control)'                     'rc 0' "$three"                             ''      0
row 'one class, batch of 1'               'rc 0' '1:>1:1'                             '-g'    1
row 'patch 2 command: one class, batch of 2' 'rc 0' '1:>1:1'                          '-g'    2
row 'three levels, batch of 3'            'rc 0' "$three"                             '-g'    3
row 'two roots, batch of 2, statistics'   'rc 0' "$three 1:>1:10 1:10>1:11"           '-g -s' 2
row 'no -g, batch of 2 (control)'         'rc 0' "$three"                             ''      2
echo "$fail failed"; [ "$fail" -eq 0 ]
