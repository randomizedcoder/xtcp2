#!/bin/sh
# i2-demo.sh TREE: tc ematch quoted strings, plain build.
# Each row: description, expected, got. "needles" is what tc filter show
# prints back for the nbyte matches after the add.
TREE="${1:?usage: i2-demo.sh <iproute2 tree>}"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip"
unshare -Urmn sh -c '
pass=0; fail=0
$IP link add d0 type dummy; $IP link set d0 up
row() { # desc expression expected
	$TC qdisc del dev d0 ingress 2>/dev/null; $TC qdisc add dev d0 ingress
	$TC filter add dev d0 ingress pref 1 protocol ip handle 1 basic match "$2" flowid 1:1 >/tmp/i2.out 2>&1; rc=$?
	case $rc in 0) r=ok;; 134|139) r=abort;; *) r=refused;; esac
	needles=$($TC filter show dev d0 ingress 2>/dev/null | grep -o "\"[^\"]*\" at" | sed "s/ at//" | cut -c1-12 | tr "\n" " ")
	got="$r $needles"; got=${got% }
	if [ "$got" = "$3" ]; then pass=$((pass+1)); echo "PASS: $1"; else fail=$((fail+1)); echo "FAIL: $1"; echo "      expected: $3"; echo "      got:      $got"; fi
	[ -s /tmp/i2.out ] && echo "      stderr: $(head -2 /tmp/i2.out | cut -c1-70 | tr "\n" "|")"
}
A513=$(printf "%0513d" 0 | tr 0 A)
A510=$(printf "%0510d" 0 | tr 0 A); B40=$(printf "%040d" 0 | tr 0 B)
row "control: one quoted string" "nbyte(\"abc\" at 0)" "ok \"abc\""
row "control: two unquoted strings" "nbyte(abc at 0) or nbyte(xy at 0)" "ok \"abc\" \"xy\""
row "two quoted strings keep their own bytes" "nbyte(\"abc\" at 0) or nbyte(\"xy\" at 0)" "ok \"abc\" \"xy\""
row "three quoted strings keep their own bytes" "nbyte(\"abcd\" at 0) or nbyte(\"xy\" at 0) or nbyte(\"q\" at 0)" "ok \"abcd\" \"xy\" \"q\""
row "a quoted string of 513 bytes (a plain build survives; ASan reports the write)" "nbyte(\"$A513\" at 0)" "ok \"AAAAAAAAAAA"
row "510 bytes, an escape, 40 bytes: no abort" "nbyte(\"$A510\\x41$B40\" at 0)" "ok \"AAAAAAAAAAA"
echo "rows: $((pass+fail)) pass: $pass fail: $fail"
'
