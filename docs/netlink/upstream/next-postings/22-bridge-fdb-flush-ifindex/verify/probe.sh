#!/bin/sh
# probe.sh TREE : TREE is a built iproute2 tree. Each row runs in its own netns.
# Ports pa (ifindex from the row) and pb (ifindex 100, or 101 if pa is 100), one static FDB entry each.
# Result: "rc N, left: <ports whose entry is still there>". Exit status is the number of failed rows.
if [ "$1" = --row ]; then
	ip=$2/ip/ip br=$2/bridge/bridge idx=$3 sel=$4 b=100
	[ "$idx" = 100 ] && b=101
	set -e
	$ip link add br0 type bridge
	$ip link add pa index $idx master br0 type dummy
	$ip link add pb index $b master br0 type dummy
	$br fdb add 02:00:00:00:00:0a dev pa master static
	$br fdb add 02:00:00:00:00:0b dev pb master static
	set +e
	$br fdb flush dev br0 $sel static >/dev/null 2>&1; rc=$?
	left=
	$br fdb show br br0 | grep -q 02:00:00:00:00:0a && left="$left pa"
	$br fdb show br br0 | grep -q 02:00:00:00:00:0b && left="$left pb"
	echo "rc $rc, left:${left:- none}"
	exit 0
fi
T=$(readlink -f "$1") me=$(readlink -f "$0") bad=0
row() { # description, ifindex of pa, selector, expected
	got=$(unshare -rn sh "$me" --row "$T" "$2" "$3" 2>&1)
	[ "$got" = "$4" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-42s expected [%s] got [%s]\n' "$v" "$1" "$4" "$got"
}
row "ordinary ifindex 100"                    100        "brport pa"   "rc 0, left: pb"
row "boundary: 32767, largest short"          32767      "brport pa"   "rc 0, left: pb"
row "boundary: 32768, first negative"         32768      "brport pa"   "rc 0, left: pb"
row "boundary: 65535, is -1 as a short"       65535      "brport pa"   "rc 0, left: pb"
row "boundary: 65536, is 0 as a short"        65536      "brport pa"   "rc 0, left: pb"
row "corner: 65636, is pb's 100 as a short"   65636      "brport pa"   "rc 0, left: pb"
row "boundary: 2147483647, largest ifindex"   2147483647 "brport pa"   "rc 0, left: pb"
row "other port selected, pa at 32768"        32768      "brport pb"   "rc 0, left: pa"
row "negative: no such port"                  32768      "brport nope" "rc 255, left: pa pb"
row "negative: ifN name, 2^31, not an ifindex"   32768      "brport if2147483648" "rc 255, left: pa pb"
row "negative: ifN name, 2^31 + 32768"        32768      "brport if2147516416" "rc 255, left: pa pb"
row "negative: ifN name, 2^32 - 1"            32768      "brport if4294967295" "rc 255, left: pa pb"
row "no brport: flushes every port"           32768      ""            "rc 0, left: none"
echo "$bad failed"
exit $bad
