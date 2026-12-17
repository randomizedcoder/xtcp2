#!/bin/sh
# i3-demo.sh TREE: tc flower MAC and enc option parsing, plain build.
# Each row: description, expected, got. The result is ok/refused/abort
# plus what "tc filter show" prints for the option after the add.
TREE="${1:?usage: i3-demo.sh <iproute2 tree>}"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip"
unshare -Urmn sh -c '
pass=0; fail=0
$IP link add d0 type dummy; $IP link set d0 up
row() { # desc proto expected args...
	d=$1; p=$2; e=$3; shift 3
	$TC qdisc del dev d0 clsact 2>/dev/null; $TC qdisc add dev d0 clsact
	$TC filter add dev d0 ingress pref 1 protocol $p handle 1 flower "$@" >/tmp/i3.out 2>&1; rc=$?
	case $rc in 0) r=ok;; 134|139) r=abort;; *) r=refused;; esac
	s=$($TC filter show dev d0 ingress 2>/dev/null | grep -E "_opts|_mac|arp_sha" | sed "s/^ *//" | cut -c1-60)
	got="$r${s:+ $s}"
	if [ "$got" = "$e" ]; then pass=$((pass+1)); echo "PASS: $d"; else fail=$((fail+1)); echo "FAIL: $d"; echo "      expected: $e"; echo "      got:      $got"; fi
	[ -s /tmp/i3.out ] && echo "      stderr: $(head -1 /tmp/i3.out | cut -c1-70)"
}
M=02:00:00:00:00:01
Z4095=$(printf "%04095d" 0); Z4096=$(printf "%04096d" 0)
G4096="0102:80:$(printf "%04088d" 0)"
E5000="$(printf "%05000d" 0 | tr 0 1):1"
echo "--- MAC address length"
row "a one-byte MAC address is refused" ip "refused" dst_mac aa
row "a dotted quad as MAC address is refused" ip "refused" dst_mac 1.2.3.4
row "a one-byte arp_sha is refused" arp "refused" arp_sha aa
row "control: a six-byte MAC address" ip "ok dst_mac $M" dst_mac $M
echo "--- MAC mask prefix length"
row "prefix /0 matches any address (no mask bits)" ip "ok" dst_mac $M/0
row "prefix /49 is refused" ip "refused" dst_mac $M/49
row "prefix /64 is refused" ip "refused" dst_mac $M/64
row "prefix /65 is refused" ip "refused" dst_mac $M/65
row "control: prefix /1" ip "ok dst_mac $M/1" dst_mac $M/1
row "control: prefix /48" ip "ok dst_mac $M" dst_mac $M/48
echo "--- enc option buffers"
row "erspan_opts with one field is refused, no abort" ip "refused" erspan_opts 1
row "erspan_opts with a 5000-byte field is refused, no abort" ip "refused" erspan_opts "$E5000"
row "vxlan_opts of 4096 bytes is refused" ip "refused" vxlan_opts "$Z4096"
row "geneve_opts of 4096 bytes is refused (the kernel refuses it too)" ip "refused" geneve_opts "$G4096"
row "control: vxlan_opts of 4095 bytes" ip "ok vxlan_opts 0/4784127" vxlan_opts "$Z4095"
row "control: erspan_opts with four fields" ip "ok erspan_opts 1:2:0:0/1:4294967295:0:0" erspan_opts 1:2:3:4
echo "--- gtp option fields"
row "gtp_opts with one field is refused, no abort" ip "refused" gtp_opts 1
row "gtp_opts with a mask is accepted, no abort" ip "ok gtp_opts 01:02/ff:ff" gtp_opts 1:2/ff
row "gtp_opts with a third field is refused" ip "refused" gtp_opts 1:2:3
row "control: gtp_opts with two fields" ip "ok gtp_opts 01:02/ff:ff" gtp_opts 1:2
echo "rows: $((pass+fail)) pass: $pass fail: $fail"
'
