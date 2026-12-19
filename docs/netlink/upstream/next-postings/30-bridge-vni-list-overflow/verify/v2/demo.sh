#!/bin/sh
# i1-demo.sh TREE: "bridge vni add" with N single vnis, plain build.
# Each row: description, expected (ok/refused/abort, vnis installed), got.
# Rows 3-4 expect "refused"; "ok, N installed" with N = the list length is
# also a correct result and is noted as such in the README.
TREE="${1:?usage: i1-demo.sh <iproute2 tree>}"
export BR="$TREE/bridge/bridge" IP="$TREE/ip/ip"
unshare -Urmn sh -c '
pass=0; fail=0
list() { seq -s, 100 2 $((98 + 2 * $1)); }  # odd gaps: no ranges in show
row() { # desc dev n exp_rc exp_installed
	$IP link del vx0 2>/dev/null
	$IP link add vx0 type vxlan external vnifilter dstport 4789 || { echo "SKIP: no vxlan vnifilter"; exit 4; }
	$BR vni add dev "$2" vni "$(list $3)" >/tmp/i1.out 2>&1; rc=$?
	n=$($BR vni show dev vx0 2>/dev/null | grep -c "[0-9]")
	case $rc in 0) r=ok;; 134|139) r=abort;; *) r=refused;; esac
	got="$r, $n installed"; exp="$4, $5 installed"
	if [ "$got" = "$exp" ]; then pass=$((pass+1)); echo "PASS: $1"; else fail=$((fail+1)); echo "FAIL: $1"; echo "      expected: $exp"; echo "      got:      $got"; fi
	echo "      stderr: $(sort -u /tmp/i1.out | head -3 | cut -c1-70 | tr "\n" "|")"
}
row "control: 1 vni" vx0 1 ok 1
row "control: 83 vnis" vx0 83 ok 83
row "84 vnis: refused by bridge, or all installed" vx0 84 refused 0
row "90 vnis: refused by bridge, or all installed" vx0 90 refused 0
row "91 vnis: refused, no abort" vx0 91 refused 0
row "200 vnis: refused, no abort" vx0 200 refused 0
row "91 vnis on a device that does not exist: refused, no abort" nosuch 91 refused 0
echo "rows: $((pass+fail)) pass: $pass fail: $fail"
'
