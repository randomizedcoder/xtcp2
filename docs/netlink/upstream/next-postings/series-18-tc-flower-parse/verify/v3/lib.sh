#!/bin/sh
# lib.sh: sourced by demo.sh and demo-next.sh, which run in a new network namespace. Needs TC and IP.
# row DESC PROTO EXPECTED ARGS... adds one flower filter and compares
# "<result> <what tc filter show prints>" with EXPECTED. result is one of
#   ok        exit 0
#   refused   tc or the kernel said no (exit 1 or 2), no sanitizer report
#   crash     SIGSEGV (139) or abort (134)
#   sanitizer an ASan or UBSan report on stderr
pass=0; fail=0
T=$(mktemp)
$IP link add d0 type dummy; $IP link set d0 up
row() {
	d=$1; p=$2; e=$3; shift 3
	$TC qdisc del dev d0 clsact 2>/dev/null; $TC qdisc add dev d0 clsact
	$TC filter add dev d0 ingress pref 1 protocol "$p" handle 1 flower "$@" >"$T" 2>&1; rc=$?
	if grep -q -E "AddressSanitizer|runtime error" "$T"; then r=sanitizer
	else case $rc in 0) r=ok;; 134|139) r=crash;; *) r=refused;; esac; fi
	s=$($TC filter show dev d0 ingress 2>/dev/null | grep -E "_opts|_mac|arp_sha|arp_tha" | sed "s/^ *//" | cut -c1-100)
	got="$r${s:+ $s}"
	if [ "$got" = "$e" ]; then pass=$((pass+1)); echo "PASS: $d"
	else fail=$((fail+1)); echo "FAIL: $d"; echo "      expected: $e"; echo "      got:      $got (exit $rc)"; fi
	l=$(grep -v "^=*$" "$T" | head -1 | cut -c1-90)
	[ -n "$l" ] && echo "      stderr: $l"
}
z() { printf "%0$1d" 0; }
done_rows() { rm -f "$T"; echo "rows: $((pass+fail)) pass: $pass fail: $fail"; }
