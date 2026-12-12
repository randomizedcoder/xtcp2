#!/bin/sh
# probe.sh TREE : TREE is a built iproute2 tree. Each row runs in its own net and mount namespace
# (tc reads ematch_map from /usr/share/iproute2, so a tmpfs is mounted over /usr).
# Result: "rc N" then the filter's ematch as tc shows it, or the first line of the error.
if [ "$1" = --row ]; then
	T=$2 kind=$3; shift 3
	mount -t tmpfs none /usr && mkdir -p /usr/share/iproute2 && cp "$T/etc/iproute2/ematch_map" /usr/share/iproute2/ || exit 9
	tc=$T/tc/tc
	"$T/ip/ip" link add d0 type dummy
	$tc qdisc add dev d0 root handle 1: htb
	$tc class add dev d0 parent 1: classid 1:1 htb rate 1mbit
	err=$($tc filter add dev d0 parent 1: protocol ip prio 1 $kind "$@" 2>&1); rc=$?
	shown=$($tc filter show dev d0 parent 1: | sed -n 's/^  \([A-Zc]\)/\1/p' | tr -s ' \n' ' ' | sed 's/ *$//')
	echo "rc $rc: ${shown:-$(echo "$err" | head -1)}"
	exit 0
fi
T=$(readlink -f "$1") me=$(readlink -f "$0") bad=0
row() { # description, expected, filter kind, words after it
	d=$1 e=$2; shift 2
	got=$(unshare -rnm sh "$me" --row "$T" "$@" 2>&1)
	[ "$got" = "$e" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-44s expected [%s] got [%s]\n' "$v" "$d" "$e" "$got"
}
C='cmp(u8 at 0 layer 1 eq 1)'
row "positive: match is the last word"            "rc 0: $C"   basic match 'cmp(u8 at 0 eq 1)'
row "positive: match split over words, last"      "rc 0: $C"   basic match 'cmp(u8' at 0 eq '1)'
row "positive: two matches joined by and, last"   "rc 0: $C AND cmp(u8 at 1 layer 1 eq 2)" basic match 'cmp(u8 at 0 eq 1)' and 'cmp(u8 at 1 eq 2)'
row "positive: classid after the match"           "rc 0: $C"   basic match 'cmp(u8 at 0 eq 1)' classid 1:1
row "positive: action after the match"            "rc 0: $C"   basic match 'cmp(u8 at 0 eq 1)' action drop
row "positive: cgroup filter, match last"         "rc 0: $C"   "handle 1: cgroup" match 'cmp(u8 at 0 eq 1)'
row "flow filter, match last: parsed, kernel refuses flow in a userns" "rc 2: RTNETLINK answers: Operation not supported" flow map key dst baseclass 1:1 match 'cmp(u8 at 0 eq 1)'
row "negative: unknown word after the match"      'rc 1: What is "bogus"?' basic match 'cmp(u8 at 0 eq 1)' bogus
row "negative: dangling and"                      'rc 1: Parse error: syntax error' basic match 'cmp(u8 at 0 eq 1)' and
row "negative: unbalanced bracket"                'rc 1: Parse error: syntax error' basic match 'cmp(u8 at 0 eq 1'
row "corner: match keyword with nothing after"    'rc 255: Command line is not complete. Try option "help"' basic match
echo "$bad failed"
exit $bad
