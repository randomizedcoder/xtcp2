#!/bin/sh
# lib.sh: sourced by demo.sh and demo-next.sh, which run in a new network namespace. Needs TC and IP.
# row DESC EXPECTED EXPRESSION adds one basic filter with the ematch EXPRESSION and compares
# "<result> <the nbyte needles tc filter show prints>" with EXPECTED. result is one of
#   ok        exit 0
#   refused   tc or the kernel said no, no sanitizer report
#   crash     SIGSEGV (139) or abort (134)
#   sanitizer an ASan or UBSan report on stderr
# With NEEDLE=len the needles are shown as their lengths.
pass=0; fail=0
T=$(mktemp)
$IP link add d0 type dummy; $IP link set d0 up
needles() {
	$TC filter show dev d0 ingress 2>/dev/null | grep -o '"[^"]*" at' | sed 's/ at$//' |
	if [ "${NEEDLE:-}" = len ]; then awk '{ print length($0) - 2 }'; else cat; fi | tr '\n' ' '
}
row() {
	d=$1; e=$2
	$TC qdisc del dev d0 ingress 2>/dev/null; $TC qdisc add dev d0 ingress
	$TC filter add dev d0 ingress pref 1 protocol ip handle 1 basic match "$3" flowid 1:1 >"$T" 2>&1; rc=$?
	if grep -q -E "AddressSanitizer|runtime error" "$T"; then r=sanitizer
	else case $rc in 0) r=ok;; 134|139) r=crash;; *) r=refused;; esac; fi
	s=$(needles); s=${s% }
	got="$r${s:+ $s}"
	if [ "$got" = "$e" ]; then pass=$((pass+1)); echo "PASS: $d"
	else fail=$((fail+1)); echo "FAIL: $d"; echo "      expected: $e"; echo "      got:      $got (exit $rc)"; fi
	l=$(grep -v "^=*$" "$T" | head -1 | cut -c1-90)
	[ -n "$l" ] && echo "      stderr: $l"
}
rep() { printf "%0$1d" 0 | tr 0 "$2"; }
done_rows() { rm -f "$T"; echo "rows: $((pass+fail)) pass: $pass fail: $fail"; }
