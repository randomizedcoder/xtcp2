#!/bin/sh
# SPDX-License-Identifier: GPL-2.0
set -eu

if [ "${1:-}" = "--case" ]; then
	shift
	ip_bin=$1
	bridge_bin=$2
	mode=$3
	bad_vlan=${4:-}

	has_mac()
	{
		"$bridge_bin" fdb show br "$1" | grep -q "$2"
	}

	case "$mode" in
	b115)
		"$ip_bin" link add br0 type bridge
		"$ip_bin" link add pa index 32768 type dummy
		"$ip_bin" link add pb index 100 type dummy
		"$ip_bin" link set pa master br0
		"$ip_bin" link set pb master br0
		"$bridge_bin" fdb add 02:00:00:00:00:0a dev pa master static
		"$bridge_bin" fdb add 02:00:00:00:00:0b dev pb master static
		"$bridge_bin" fdb flush dev br0 brport pa static
		! has_mac br0 02:00:00:00:00:0a
		has_mac br0 02:00:00:00:00:0b
		;;
	b116)
		"$ip_bin" link add br0 type bridge
		"$ip_bin" link add pa type dummy
		"$ip_bin" link set pa master br0
		"$bridge_bin" fdb add 02:00:00:00:00:0a dev pa master static
		if "$bridge_bin" fdb flush dev br0 vlan "$bad_vlan" static; then
			exit 1
		fi
		has_mac br0 02:00:00:00:00:0a
		;;
	b116-valid)
		"$ip_bin" link add br0 type bridge vlan_filtering 1
		"$ip_bin" link add pa type dummy
		"$ip_bin" link set pa master br0
		"$bridge_bin" fdb add 02:00:00:00:00:0a dev pa master static vlan 1
		"$bridge_bin" fdb flush dev br0 vlan 1 static
		! has_mac br0 02:00:00:00:00:0a
		;;
	b117)
		"$ip_bin" link add br0 type bridge
		"$ip_bin" link add pa type dummy
		"$ip_bin" link set pa master br0
		"$bridge_bin" fdb add 02:00:00:00:00:0a dev pa master static
		if "$bridge_bin" fdb flush dev br0 help static >/dev/null 2>&1; then
			exit 1
		fi
		has_mac br0 02:00:00:00:00:0a
		;;
	*)
		exit 2
		;;
	esac
	exit 0
fi

if [ "$#" -ne 3 ]; then
	echo "usage: $0 IP STOCK_BRIDGE PATCHED_BRIDGE" >&2
	exit 2
fi

ip_bin=$(readlink -f "$1")
stock_bridge=$(readlink -f "$2")
patched_bridge=$(readlink -f "$3")
script=$(readlink -f "$0")

run_case()
{
	unshare -rn "$script" --case "$ip_bin" "$1" "$2" "${3:-}"
}

stock_reproduces()
{
	if run_case "$stock_bridge" "$1" "${2:-}" >/dev/null 2>&1; then
		echo "FAIL stock unexpectedly passed $1 ${2:-}" >&2
		exit 1
	fi
	printf 'PASS stock reproduces %-10s %s\n' "$1" "${2:-}"
}

patched_passes()
{
	if ! run_case "$patched_bridge" "$1" "${2:-}" >/dev/null 2>&1; then
		echo "FAIL patched binary failed $1 ${2:-}" >&2
		exit 1
	fi
	printf 'PASS patched fixes    %-10s %s\n' "$1" "${2:-}"
}

stock_reproduces b115
patched_passes b115

for vlan in -5 40000 65546; do
	stock_reproduces b116 "$vlan"
	patched_passes b116 "$vlan"
done

if ! run_case "$stock_bridge" b116-valid >/dev/null 2>&1; then
	echo "FAIL stock binary rejected valid VLAN 1" >&2
	exit 1
fi
patched_passes b116-valid

stock_reproduces b117
patched_passes b117

echo "PASS all iproute2 FDB flush checks"
