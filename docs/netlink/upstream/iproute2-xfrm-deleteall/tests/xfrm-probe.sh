#!/bin/sh
# Reproduce the "ip xfrm deleteall" bugs fixed by the series
# "ip xfrm: fix deleteall request building".
#
# usage: xfrm-probe.sh base|fixed /path/to/ip
#   base   expect the outcomes of unpatched iproute2 main
#   fixed  expect every row to delete all objects cleanly
#
# Each row runs in a fresh network namespace (unshare -rn), so no root is
# needed, only unprivileged user namespaces. With an AddressSanitizer
# build of ip, a stack-buffer-overflow report is detected and reported as
# "overflow"; a plain build cannot see silent overflows.
#
# Exit status: 0 if every row matched its expectation, 1 otherwise,
# 2 on usage or environment errors.
set -eu

KEY=0x00112233445566778899aabbccddeeff

# Inner mode: runs inside the namespace and prints one outcome word,
# optionally followed by detail.
if [ "${1:-}" = __row ]; then
	ip=$2 kind=$3 count=$4 attrs=$5 dir=$6
	if ! "$ip" link set lo up >/dev/null 2>&1; then
		echo "setup-failed ip link set lo up"
		exit 0
	fi
	i=1
	while [ "$i" -le "$count" ]; do
		if [ "$kind" = state ]; then
			echo "xfrm state add src 1.1.1.1 dst 2.2.2.2 proto esp spi $((0x1000 + i)) mode tunnel $attrs enc cbc(aes) $KEY"
		else
			echo "xfrm policy add src 10.$((i / 250)).$((i % 250)).0/24 dst 10.200.0.0/24 dir out $attrs tmpl src 1.1.1.1 dst 2.2.2.2 proto esp mode tunnel"
		fi
		i=$((i + 1))
	done >"$dir/batch"
	if ! "$ip" -batch "$dir/batch" >"$dir/setup.out" 2>&1; then
		echo "setup-failed $(head -1 "$dir/setup.out")"
		exit 0
	fi
	# Count objects; fails if the listing itself fails, so a broken
	# listing is never mistaken for zero objects.
	count_objs() {
		"$ip" xfrm "$kind" >"$dir/list.out" 2>&1 || return 1
		grep -c '^src' "$dir/list.out" || true
	}
	if ! before=$(count_objs); then
		echo "setup-failed listing: $(head -1 "$dir/list.out")"
		exit 0
	fi
	if [ "$before" != "$count" ]; then
		echo "setup-failed created $before of $count"
		exit 0
	fi
	rc=0
	ASAN_OPTIONS=detect_leaks=0 "$ip" xfrm "$kind" deleteall >"$dir/run.out" 2>&1 || rc=$?
	if ! after=$(count_objs); then
		echo "list-failed rc=$rc $(head -1 "$dir/list.out")"
		exit 0
	fi
	if grep -q 'AddressSanitizer: stack-buffer-overflow' "$dir/run.out"; then
		echo "overflow rc=$rc left=$after"
	elif [ "$rc" -eq 0 ] && [ "$after" -eq 0 ]; then
		echo "ok"
	else
		echo "fail rc=$rc left=$after $(grep -v '^==' "$dir/run.out" | head -1)"
	fi
	exit 0
fi

usage() {
	echo "usage: $0 base|fixed /path/to/ip" >&2
	exit 2
}

[ $# -eq 2 ] || usage
mode=$1
ip=$2
case $mode in base|fixed) ;; *) usage ;; esac
[ -x "$ip" ] || { echo "$ip: not executable" >&2; exit 2; }
unshare -rn true 2>/dev/null || { echo "unshare -rn failed: user namespaces unavailable" >&2; exit 2; }

if grep -qa __asan_init "$ip"; then
	build=asan
else
	build=plain
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

# description | kind | count | attrs | expected on base, ASan | expected on base, plain
# Expected on fixed is always "ok".
ROWS='state: 1 SA|state|1||ok|ok
state: 136 SAs, the most that fit|state|136||ok|ok
state: 137 SAs, last request ends 28 bytes past|state|137||overflow|ok
state: 200 SAs|state|200||overflow|fail
state: 200 SAs with mark|state|200|mark 7|overflow|fail
policy: 1 with mark and if_id|policy|1|mark 7 if_id 3|ok|ok
policy: 85 with mark|policy|85|mark 7|ok|ok
policy: 79 with mark and if_id|policy|79|mark 7 if_id 3|overflow|ok
policy: 300 with mark and if_id|policy|300|mark 7 if_id 3|overflow|ok
policy: 300 without attributes|policy|300||ok|ok'

echo "ip: $ip ($build build), expecting: $mode"
echo "$ROWS" | {
	failed=0
	n=0
	while IFS='|' read -r desc kind count attrs base_asan base_plain; do
		n=$((n + 1))
		if [ "$mode" = fixed ]; then
			expected=ok
		elif [ "$build" = asan ]; then
			expected=$base_asan
		else
			expected=$base_plain
		fi
		mkdir "$tmp/$n"
		got=$(unshare -rn sh "$0" __row "$ip" "$kind" "$count" "$attrs" "$tmp/$n") ||
			got="error row exited $?"
		if [ "${got%% *}" = "$expected" ]; then
			verdict=PASS
		else
			verdict=FAIL
			failed=$((failed + 1))
		fi
		printf '%s  %-52s expected %-8s got %s\n' "$verdict" "$desc" "$expected" "$got"
	done
	echo "$failed of $n rows did not match"
	[ "$failed" -eq 0 ]
}
