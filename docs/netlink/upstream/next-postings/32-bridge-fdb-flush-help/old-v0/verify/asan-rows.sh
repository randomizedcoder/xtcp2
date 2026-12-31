#!/bin/sh
# asan-rows.sh STOCK_DIR PATCHED_DIR: the VM's 16 rows, run in a user and
# network namespace with ASan+UBSan builds; checks exit status and sanitizer output.
# Run as: unshare -rn sh asan-rows.sh STOCK PATCHED
set -u
stock=$1
patched=$2

reset() {
	ip=$1/ip/ip
	br=$1/bridge/bridge
	for l in br0 d0 d1; do "$ip" link del "$l" 2>/dev/null; done
	"$ip" link add br0 type bridge vlan_filtering 1
	"$ip" link add d0 type dummy
	"$ip" link set d0 master br0
	"$ip" link set br0 up
	"$ip" link set d0 up
	"$br" vlan add dev d0 vid 20
	"$br" vlan add dev br0 vid 20 self
	"$br" fdb add 02:00:00:00:00:a1 dev d0 master static
	"$br" fdb add 02:00:00:00:00:a2 dev d0 master permanent
	"$br" fdb add 02:00:00:00:00:a3 dev d0 master dynamic
	"$br" fdb add 02:00:00:00:00:a4 dev d0 master static vlan 20
	"$ip" link add d1 type dummy
	"$ip" addr add 10.0.0.1/24 dev d1
	"$ip" link set d1 up
}

fail=0
# name|tool|arguments|expected stock status|expected patched status
while IFS='|' read -r name tool args want_s want_p; do
	got=""
	for b in stock patched; do
		if [ "$b" = stock ]; then dir=$stock; else dir=$patched; fi
		reset "$dir" </dev/null >/dev/null 2>&1
		# up to ten words per row, none quoted
		IFS=" " read -r a1 a2 a3 a4 a5 a6 a7 a8 a9 a10 <<ARGS
$args
ARGS
		out=$("$dir/$tool" ${a1:+"$a1"} ${a2:+"$a2"} ${a3:+"$a3"} ${a4:+"$a4"} ${a5:+"$a5"} \
			${a6:+"$a6"} ${a7:+"$a7"} ${a8:+"$a8"} ${a9:+"$a9"} ${a10:+"$a10"} </dev/null 2>&1)
		rc=$?
		san=$(printf '%s\n' "$out" | grep -c -E 'AddressSanitizer|runtime error')
		got="$got $b=$rc san=$san"
		[ "$san" -eq 0 ] || fail=1
	done
	s=$(echo "$got" | sed -n 's/.*stock=\([0-9]*\).*/\1/p')
	p=$(echo "$got" | sed -n 's/.*patched=\([0-9]*\).*/\1/p')
	v=PASS
	if [ "$s" != "$want_s" ] || [ "$p" != "$want_p" ]; then v=FAIL; fail=1; fi
	printf '%-4s %-13s%s (want stock %s patched %s)\n' "$v" "$name" "$got" "$want_s" "$want_p"
done <<'ROWS'
fl_static|bridge/bridge|fdb flush dev br0 static|0|0
fl_perm|bridge/bridge|fdb flush dev br0 permanent|0|0
fl_dyn|bridge/bridge|fdb flush dev br0 dynamic|0|0
fl_none|bridge/bridge|fdb flush dev br0|0|0
fl_help_perm|bridge/bridge|fdb flush dev br0 help permanent|0|255
fl_help_dyn|bridge/bridge|fdb flush dev br0 help dynamic|0|255
fl_help_vlan|bridge/bridge|fdb flush dev br0 help vlan 20|255|255
fl_help_last|bridge/bridge|fdb flush dev br0 static help|255|255
vl_add_ctl|bridge/bridge|vlan add dev d0 vid 30 pvid untagged|0|0
vl_add_help|bridge/bridge|vlan add dev d0 vid 30 help pvid untagged|0|255
vl_set_ctl|bridge/bridge|vlan set dev d0 vid 20 state 1|0|0
vl_set_help|bridge/bridge|vlan set dev d0 vid 20 help state 1|0|255
vg_set_ctl|bridge/bridge|vlan global set dev br0 vid 20 mcast_snooping 0|0|0
vg_set_help|bridge/bridge|vlan global set dev br0 vid 20 help mcast_snooping 0|0|255
ne_add_ctl|ip/ip|neigh add 10.0.0.2 lladdr 02:00:00:00:00:b1 dev d1|0|0
ne_add_help|ip/ip|neigh add help 10.0.0.2 lladdr 02:00:00:00:00:b1 dev d1|0|0
ROWS
exit "$fail"
