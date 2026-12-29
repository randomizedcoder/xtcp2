#!/bin/sh
# leaks.sh TREE: what LeakSanitizer counts after a batch of five filters,
# once with the needles quoted and once without. TREE must be an ASan build.
TREE="${1:?usage: leaks.sh <iproute2 ASan tree>}"
[ -n "${IN_NS:-}" ] || exec env IN_NS=1 unshare -Urmn "$0" "$@"
TC="$TREE/tc/tc"; IP="$TREE/ip/ip"
export ASAN_OPTIONS=detect_leaks=1
B=$(mktemp)
ASAN_OPTIONS=detect_leaks=0 $IP link add d0 type dummy
count() {
	ASAN_OPTIONS=detect_leaks=0 $TC qdisc del dev d0 ingress 2>/dev/null
	ASAN_OPTIONS=detect_leaks=0 $TC qdisc add dev d0 ingress
	for i in 1 2 3 4 5; do
		echo "filter add dev d0 ingress pref $i protocol ip basic match 'nbyte($2 at 0) or nbyte($3 at 0)' flowid 1:1"
	done >"$B"
	s=$($TC -batch "$B" 2>&1 | grep "^SUMMARY")
	n=$(ASAN_OPTIONS=detect_leaks=0 $TC filter show dev d0 ingress | grep -c "nbyte")
	echo "$1: ${s:-no leak summary}; nbyte matches installed: $n"
}
count "five filters, needles quoted" '"abc"' '"xy"'
count "five filters, needles without quotes" abc xy
rm -f "$B"
