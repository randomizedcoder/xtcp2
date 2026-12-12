#!/bin/sh
# probe.sh IP : IP is a stock ip binary; run as root on the kernel under test (L2TP, L2TP_V3, L2TP_ETH).
# Tunnels 1-3 are UDP encap on lo, tunnel 9 is IP encap. Each row runs its steps from a clean state.
# A step is "aT:S" (add session S to tunnel T) or "dT:S" (delete it). Result: the rc of each step, then
# "sessions N devices M" from "ip l2tp show session" and "ip link".
IP=$1 bad=0
reset() {
	for t in 1 2 3 9; do $IP l2tp del tunnel tunnel_id $t 2>/dev/null; done
	i=0; while $IP -o link | grep -q l2tpeth && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
	for t in 1 2 3; do
		$IP l2tp add tunnel tunnel_id $t peer_tunnel_id $t encap udp local 127.0.0.1 remote 127.0.0.1 \
			udp_sport 500$t udp_dport 600$t
	done
	$IP l2tp add tunnel tunnel_id 9 peer_tunnel_id 9 encap ip local 127.0.0.1 remote 127.0.0.2
}
row() { # description, expected, steps
	d=$1 e=$2; shift 2
	reset; got=
	for s in "$@"; do
		t=${s#?}; id=${t#*:}; t=${t%:*}
		case $s in
		a*) $IP l2tp add session tunnel_id $t session_id $id peer_session_id $id >/dev/null 2>&1 ;;
		d*) $IP l2tp del session tunnel_id $t session_id $id >/dev/null 2>&1 ;;
		esac
		got="$got$?,"
	done
	got="$got sessions $($IP l2tp show session | grep -c '^Session') devices $($IP -o link | grep -c l2tpeth)"
	[ "$got" = "$e" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-58s expected [%s] got [%s]\n' "$v" "$d" "$e" "$got"
}
$IP link set lo up
row "positive: one session"                                   "0, sessions 1 devices 1"         a1:2
row "positive: two ids in one tunnel"                         "0,0, sessions 2 devices 2"       a1:2 a1:3
row "positive: same id in two UDP tunnels"                    "0,0, sessions 2 devices 2"       a1:2 a2:2
row "positive: same id in three UDP tunnels"                  "0,0,0, sessions 3 devices 3"     a1:2 a2:2 a3:2
row "negative: same id twice in one UDP tunnel"               "0,2, sessions 1 devices 1"       a1:2 a1:2
row "negative: twice in the first of two tunnels"             "0,0,2, sessions 2 devices 2"     a1:2 a2:2 a1:2
row "negative: twice in the second of two tunnels"            "0,0,2, sessions 2 devices 2"     a1:2 a2:2 a2:2
row "negative: twice in the third of three tunnels"           "0,0,0,2, sessions 3 devices 3"   a1:2 a2:2 a3:2 a3:2
row "negative: twice in the first, after the first was re-added" "0,0,0,0,2, sessions 2 devices 2" a1:2 a2:2 d1:2 a1:2 a1:2
row "negative: same id twice in an IP tunnel (as before)"     "0,2, sessions 1 devices 1"       a9:2 a9:2
row "negative: id of an IP tunnel in a UDP tunnel (as before)" "0,2, sessions 1 devices 1"      a9:2 a1:2
row "negative: id of a UDP tunnel in an IP tunnel (as before)" "0,2, sessions 1 devices 1"      a1:2 a9:2
row "corner: refused add, then one delete removes the session" "0,2,0, sessions 0 devices 0"    a1:2 a1:2 d1:2
row "corner: refused add, then a second delete fails"         "0,2,0,2, sessions 0 devices 0"   a1:2 a1:2 d1:2 d1:2
row "corner: delete, then add the id again"                   "0,0,0, sessions 1 devices 1"     a1:2 d1:2 a1:2
row "corner: collision list emptied, then reused"             "0,0,0,0,0,0, sessions 2 devices 2" a1:2 a2:2 d1:2 d2:2 a2:2 a1:2
reset; for t in 1 2 3 9; do $IP l2tp del tunnel tunnel_id $t; done
echo "$bad failed"
