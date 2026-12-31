#!/bin/bash
# fwd.sh: does a frame use a VXLAN FDB entry that was added with a source VNI
# other than the device VNI?  Two namespaces, VXLAN id 100 between them, ping.
#
# Underlay: a veth pair by default.  With PORT_A and PORT_B set, those two
# (cabled together) ports are moved into the namespaces instead.
# TCPDUMP=/path/to/tcpdump adds the outer destination of each sent packet.
# Run as root.  Every row starts from fresh namespaces.

set -e
export LC_ALL=C
A=k3a-a-$$; B=k3a-b-$$
own_a=0; own_b=0
pid=
if [[ -n $PORT_A && -z $PORT_B || -z $PORT_A && -n $PORT_B ]]; then
	echo "set both PORT_A and PORT_B" >&2
	exit 2
fi
MA=02:00:00:00:0a:01; MB=02:00:00:00:0b:01
UA=192.0.2.10; UB=192.0.2.1; UX=192.0.2.2	# UX: a remote nobody decapsulates
IFA=${PORT_A:-ul-a}; IFB=${PORT_B:-ul-b}
CAP=$(mktemp); pass=0; fail=0

cleanup() {
	if [[ -n $pid ]]; then
		kill -INT "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
		pid=
	fi
	if ((own_a)); then
		ip netns del "$A"
		own_a=0
	fi
	if ((own_b)); then
		ip netns del "$B"
		own_b=0
	fi
	# Allow physical ports to return before the next setup.
	sleep 0.3
}
trap 'cleanup; rm -f "$CAP"' EXIT

# setup A_VXLAN_OPTS: build both ends; no FDB entry for MB on A yet
setup() {
	cleanup
	ip netns add "$A"
	own_a=1
	ip netns add "$B"
	own_b=1
	if [ -n "$PORT_A" ]; then
		ip link set "$PORT_A" netns $A; ip link set "$PORT_B" netns $B
	else
		ip link add "$IFA" netns $A type veth peer name "$IFB" netns $B
	fi
	ip -n $A addr add $UA/24 dev "$IFA"; ip -n $A link set "$IFA" up
	ip -n $B addr add $UB/24 dev "$IFB"; ip -n $B link set "$IFB" up
	for _ in $(seq 50); do
		[ "$(ip netns exec $A cat "/sys/class/net/$IFA/carrier" 2>/dev/null)" = 1 ] &&
		[ "$(ip netns exec $B cat "/sys/class/net/$IFB/carrier" 2>/dev/null)" = 1 ] && break
		sleep 0.2
	done
	# packets for UX leave on the wire but no host owns the address
	ip -n $A neigh add $UX lladdr 02:00:00:00:0f:0f dev "$IFA" nud permanent

	# no IPv6 on the overlay: its multicast would be flooded and counted
	ip netns exec $A sh -c 'echo 1 > /proc/sys/net/ipv6/conf/default/disable_ipv6'
	ip netns exec $B sh -c 'echo 1 > /proc/sys/net/ipv6/conf/default/disable_ipv6'
	ip -n $A link add vxa address $MA type vxlan id 100 local $UA dstport 4789 "$1"
	ip -n $A addr add 10.0.0.1/24 dev vxa; ip -n $A link set vxa up
	ip -n $A neigh add 10.0.0.2 lladdr $MB dev vxa nud permanent

	ip -n $B link add vxb address $MB type vxlan id 100 local $UB dstport 4789 nolearning
	ip -n $B addr add 10.0.0.2/24 dev vxb; ip -n $B link set vxb up
	ip -n $B neigh add 10.0.0.1 lladdr $MA dev vxb nud permanent
	bridge -n $B fdb add $MA dev vxb self dst $UA
}

# probe: 3 pings A -> B; sets GOT (replies), TO_B and TO_X (outer packets sent)
probe() {
	local output rc=0
	: > "$CAP"; TO_B=n/a; TO_X=n/a
	if [ -n "$TCPDUMP" ]; then
		ip netns exec $A "$TCPDUMP" -nli "$IFA" -Q out udp dst port 4789 > "$CAP" &
		pid=$!
		sleep 1
		kill -0 "$pid"
	fi
	# ping exits 1 for the expected no-reply cases.
	output=$(ip netns exec $A ping -c 3 -W 1 10.0.0.2) || rc=$?
	if ((rc > 1)); then return "$rc"; fi
	GOT=$(sed -n 's/.* \([0-9]*\) \(packets \)\?received.*/\1/p' <<< "$output")
	if [ -n "$TCPDUMP" ]; then
		sleep 1
		kill -INT "$pid"
		wait "$pid"
		pid=
		TO_B=$(awk -v dst="$UB.4789:" '$5 == dst {n++} END {print n+0}' "$CAP")
		TO_X=$(awk -v dst="$UX.4789:" '$5 == dst {n++} END {print n+0}' "$CAP")
	fi
}

# row DESCRIPTION EXPECTED GOT
row() {
	if [ "$2" = "$3" ]; then r=PASS; pass=$((pass + 1)); else r=FAIL; fail=$((fail + 1)); fi
	printf '%-4s %-62s expected: %-22s got: %s\n' "$r" "$1" "$2" "$3"
}

echo "--- forwarding: 3 pings over VXLAN id 100; replies / outer packets to $UB / to $UX"

setup nolearning
bridge -n $A fdb add $MB dev vxa self dst $UB src_vni 300
probe; row "entry added with src_vni 300" "3 replies" "$GOT replies"
echo "       outer packets: to $UB $TO_B, to $UX $TO_X; vxa: $(ip -n $A -s link show vxa | awk '/TX:/{getline; print "tx packets " $2 " errors " $3 " dropped " $4}')"

setup nolearning
bridge -n $A fdb add $MB dev vxa self dst $UB src_vni 300
bridge -n $A fdb append 00:00:00:00:00:00 dev vxa self dst $UX
probe; row "same, plus a default entry to $UX" "3 replies" "$GOT replies"
if [ -n "$TCPDUMP" ]; then
	row "outer packets to $UB / to $UX" "3 / 0" "$TO_B / $TO_X"
fi
echo "       outer packets: to $UB $TO_B, to $UX $TO_X"

setup nolearning
bridge -n $A fdb add $MB dev vxa self dst $UB
probe; row "control: entry added without src_vni" "3 replies" "$GOT replies"

setup nolearning
bridge -n $A fdb add $MB dev vxa self dst $UB src_vni 100
probe; row "control: entry added with src_vni 100" "3 replies" "$GOT replies"

setup nolearning
probe; row "control: no entry for the MAC" "0 replies" "$GOT replies"

echo "--- learning: a frame from the MAC arrives after the add with src_vni 300"
setup learning
bridge -n $A fdb add $MB dev vxa self dst $UB src_vni 300
# An unchanged permanent entry proves nothing unless the frames arrived.
before=$(ip netns exec $A cat /sys/class/net/vxa/statistics/rx_packets)
ip netns exec $B ping -c 2 -W 1 10.0.0.1 > /dev/null
after=$(ip netns exec $A cat /sys/class/net/vxa/statistics/rx_packets)
dump=$(bridge -n $A fdb show dev vxa)
n=$(awk -v mac="$MB" '$1 == mac {n++} END {print n+0}' <<< "$dump")
row "learning on: frames received / entries for the MAC" "2 / 1" "$((after - before)) / $n"
awk -v mac="$MB" '$1 == mac {print "       " $0}' <<< "$dump"

echo "--- not a pass/fail row: can the device VNI be changed?"
setup nolearning
echo "# ip link set vxa type vxlan id 200"
ip -n $A link set vxa type vxlan id 200 2>&1 | sed 's/^/  /'
echo "  device now: $(ip -n $A -d link show vxa | grep -o 'vxlan id [0-9]*')"

echo "--- rows passed: $pass, failed: $fail"
((fail == 0))
