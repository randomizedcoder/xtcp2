#!/bin/sh
# measure.sh TREE : what each enc option row does on this build. One line per row:
# description | rc | first stderr line | what "tc filter show" prints for the option
TREE="${1:?usage: measure.sh <iproute2 tree>}"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip" ASAN_OPTIONS=detect_leaks=0
unshare -Urmn sh -c '
T=$(mktemp)
$IP link add d0 type dummy; $IP link set d0 up
row() { # desc args...
	d=$1; shift
	$TC qdisc del dev d0 clsact 2>/dev/null; $TC qdisc add dev d0 clsact
	$TC filter add dev d0 ingress pref 1 protocol ip handle 1 flower "$@" >"$T" 2>&1; rc=$?
	e=$(grep -v "^=*$" "$T" | head -1 | cut -c1-110)
	s=$($TC filter show dev d0 ingress 2>/dev/null | grep -E "_opts" | sed "s/^ *//" | cut -c1-50)
	echo "$d | rc=$rc | ${e:--} | ${s:--}"
}
z() { printf "%0$1d" 0; }
echo "--- erspan without a mask"
row "erspan_opts 1 (no colon)" erspan_opts 1
row "erspan_opts, 5000-byte first field" erspan_opts "$(z 5000 | tr 0 1):1"
row "erspan_opts, 4080-byte first field" erspan_opts "$(z 4080 | tr 0 1):1:0:0"
row "control: erspan_opts 1:2:3:4" erspan_opts 1:2:3:4
echo "--- key of 4095 and 4096 bytes"
for p in vxlan erspan gtp pfcp; do
	row "${p}_opts key 4095 with mask" ${p}_opts "$(z 4095)/1"
	row "${p}_opts key 4096 with mask" ${p}_opts "$(z 4096)/1"
	row "${p}_opts mask 4095" ${p}_opts "1/$(z 4095)"
	row "${p}_opts mask 4096" ${p}_opts "1/$(z 4096)"
done
row "vxlan_opts key 4095 no mask" vxlan_opts "$(z 4095)"
row "vxlan_opts key 4096 no mask" vxlan_opts "$(z 4096)"
echo "--- geneve"
row "geneve_opts key 4095, no mask" geneve_opts "0102:80:$(z 4087)"
row "geneve_opts key 4096, no mask" geneve_opts "0102:80:$(z 4088)"
row "geneve_opts key 4095, with mask" geneve_opts "0102:80:$(z 4087)/ffff:ff:ff"
row "geneve_opts key 4096, with mask" geneve_opts "0102:80:$(z 4088)/ffff:ff:ff"
row "geneve_opts mask 4096" geneve_opts "0102:80:00/ffff:ff:$(z 4088)"
row "geneve_opts 500 short options, no mask" geneve_opts "$(i=0; while [ $i -lt 499 ]; do printf "1:1:1,"; i=$((i+1)); done)1:1:1"
row "control: geneve_opts 0102:80:00010202" geneve_opts 0102:80:00010202
rm -f "$T"
'
