#!/bin/sh
# probe.sh TREE : TREE is a built iproute2 tree. Each row adds one route in its own netns.
# Result: "rc N" then the hmac field of the installed route ("no hmac" if the route has none, "no route" if not added).
if [ "$1" = --row ]; then
	ip=$2/ip/ip kind=$3; shift 3
	$ip link set lo up
	if [ "$kind" = seg6 ]; then
		$ip -6 route add 2001:db8:5::/64 dev lo encap seg6 mode encap segs 2001:db8::1 "$@" >/dev/null 2>&1; rc=$?
	else
		$ip -6 route add 2001:db8:5::/64 dev lo encap seg6local action End.B6 srh segs 2001:db8::1 "$@" >/dev/null 2>&1; rc=$?
	fi
	r=$($ip -6 route show 2001:db8:5::/64)
	h=$(echo "$r" | grep -o 'hmac [^ ]*')
	[ -n "$r" ] || h="no route"
	echo "rc $rc: ${h:-no hmac}"
	exit 0
fi
T=$(readlink -f "$1") me=$(readlink -f "$0") bad=0
row() { # description, expected, seg6|seg6local, words after segs
	d=$1 e=$2; shift 2
	got=$(unshare -rn sh "$me" --row "$T" "$@" 2>&1)
	[ "$got" = "$e" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-46s expected [%s] got [%s]\n' "$v" "$d" "$e" "$got"
}
row "positive: seg6, no hmac"                     "rc 0: no hmac"        seg6
row "positive: seg6, hmac 5"                      "rc 0: hmac 5"         seg6 hmac 5
row "positive: seg6, hex 0x10"                    "rc 0: hmac 10"        seg6 hmac 0x10
row "boundary: seg6, 4294967295, largest"         "rc 0: hmac FFFFFFFF"  seg6 hmac 4294967295
row "boundary: seg6, 4294967296"                  "rc 255: no route"     seg6 hmac 4294967296
row "negative: seg6, not a number"                "rc 255: no route"     seg6 hmac x
row "negative: seg6, trailing letters"            "rc 255: no route"     seg6 hmac 5x
row "negative: seg6, -1 (refused on 64-bit)"      "rc 255: no route"     seg6 hmac -1
row "corner: seg6, -2^64+5 wraps to 5 (get_u32)"  "rc 0: hmac 5"         seg6 hmac -18446744073709551611
row "boundary: seg6, 0 means no hmac"             "rc 0: no hmac"        seg6 hmac 0
row "boundary: seg6, 0x0 means no hmac"           "rc 0: no hmac"        seg6 hmac 0x0
row "corner: seg6, empty word"                    "rc 255: no route"     seg6 hmac ""
row "corner: seg6, hmac ends the command"         "rc 255: no route"     seg6 hmac
row "positive: seg6local End.B6, hmac 5"          "rc 0: hmac 5"         seg6local hmac 5
row "boundary: seg6local End.B6, 0 means no hmac" "rc 0: no hmac"        seg6local hmac 0
row "negative: seg6local End.B6, not a number"    "rc 255: no route"     seg6local hmac x
row "boundary: seg6local End.B6, 4294967296"      "rc 255: no route"     seg6local hmac 4294967296
echo "$bad failed"
exit $bad
