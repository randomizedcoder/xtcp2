#!/bin/bash
# sweep.sh TREE: run each "show one entry" command with -j and say whether
# stdout is JSON. Every row is expected to print JSON ("json"). A command
# that prints nothing is "empty", anything jq cannot parse is "text".
# Runs in a new user and network namespace; only uses link types, qdiscs and
# classifiers whose modules are already loaded on this host.
if [ -z "$IN_NS" ]; then
	IN_NS=1 exec unshare -Urmn "$0" "$@"
fi
T=$1
ip=$T/ip/ip; bridge=$T/bridge/bridge; tc=$T/tc/tc; genl=$T/genl/genl
pass=0; fail=0

setup() {
	[ -d /run/netns ] && mount -t tmpfs tmpfs /run/netns
	$ip link set lo up
	$ip link add d0 type dummy; $ip link set d0 up
	$ip addr add 192.0.2.1/24 dev d0; $ip addr add 2001:db8::1/64 dev d0
	$ip neigh add 192.0.2.9 lladdr 02:00:00:00:00:01 dev d0
	$ip nexthop add id 1 dev d0
	$ip nexthop add id 2 dev d0
	$ip nexthop add id 10 group 1/2 type resilient buckets 4
	$ip rule add pref 100 from 192.0.2.0/24 table 5
	$ip addrlabel add prefix 2001:db8::/32 label 99
	$ip link add vrf1 type vrf table 10
	$ip link add br0 type bridge vlan_filtering 1 mcast_snooping 1
	$ip link add p0 type dummy; $ip link set p0 master br0
	$ip link set br0 up; $ip link set p0 up
	$bridge fdb add 02:00:00:00:0a:01 dev p0 master static
	$bridge mdb add dev br0 port p0 grp 239.1.1.1 permanent
	$bridge vlan add dev p0 vid 10
	$ip link add vx0 type vxlan id 100 dstport 4789 local 192.0.2.1 nolearning
	$bridge fdb add 02:00:00:00:0b:01 dev vx0 self dst 192.0.2.7
	$ip link add vx1 type vxlan dstport 4790 external vnifilter; $bridge vni add dev vx1 vni 200
	$ip link add gre1 type gre local 192.0.2.1 remote 192.0.2.2
	$ip link add sit1 type sit local 192.0.2.1 remote 192.0.2.3
	$ip link add link d0 name d0.5 type vlan id 5
	$ip link add link d0 name ms0 type macsec
	$ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 6000
	$ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2
	$ip mptcp endpoint add 192.0.2.1 id 3 signal
	$ip netns add n1 2>/dev/null; $ip netns set n1 7 2>/dev/null
	$ip tuntap add dev tap0 mode tap 2>/dev/null
	$tc qdisc add dev d0 root handle 1: htb
	$tc class add dev d0 parent 1: classid 1:1 htb rate 1mbit
	$tc filter add dev d0 parent 1: pref 5 handle 0x1 protocol ip matchall action gact ok index 7
	$tc qdisc add dev d0 ingress
	$tc chain add dev d0 ingress chain 3
	# a tcp_metrics entry is only saved on some closes; try until there is one
	tries=0
	while [ "$tries" -lt 80 ] && [ -z "$($ip tcp_metrics show)" ]; do
		tries=$((tries+1))
		nc -l -p 5555 >/dev/null 2>&1 & s=$!; sleep 0.5
		echo hello | nc -c 127.0.0.1 5555 >/dev/null 2>&1; sleep 0.3
		kill $s 2>/dev/null; wait
	done
	echo "setup: tcp_metrics entry after $tries tries: $($ip tcp_metrics show | grep -c .)"
}

# description | tool | arguments after -j | expected
rows='
ip link show of one device|ip|link show dev d0|json
ip -d link show of one vxlan|ip|-d link show dev vx0|json
ip -s link show of one device|ip|-s link show dev d0|json
ip link show of one vrf by type|ip|link show type vrf|json
ip link afstats of one device|ip|link afstats dev d0|json
ip link xstats of bridges|ip|link xstats type bridge dev br0|json
ip addr show of one device|ip|addr show dev d0|json
ip addrlabel list|ip|addrlabel list|json
ip route get|ip|route get 192.0.2.9|json
ip route get with fibmatch|ip|route get fibmatch 192.0.2.9|json
ip -6 route get|ip|-6 route get 2001:db8::9|json
ip route show of one prefix|ip|route show 192.0.2.0/24|json
ip rule show of one pref|ip|rule show pref 100|json
ip neigh get|ip|neigh get 192.0.2.9 dev d0|json
ip neigh show of one device|ip|neigh show dev d0|json
ip ntable show of one table and device|ip|ntable show dev d0 name arp_cache|json
ip nexthop get|ip|nexthop get id 1|json
ip nexthop show of one id|ip|nexthop show id 1|json
ip nexthop bucket get|ip|nexthop bucket get id 10 index 0|json
ip nexthop bucket show of one group|ip|nexthop bucket show id 10|json
ip token get|ip|token get dev d0|json
ip token list|ip|token list|json
ip netns list-id|ip|netns list-id|json
ip netns list|ip|netns list|json
ip mptcp limits show|ip|mptcp limits show|json
ip mptcp endpoint show of one id|ip|mptcp endpoint show id 3|json
ip mptcp endpoint show|ip|mptcp endpoint show|json
ip maddr show of one device|ip|maddr show dev d0|json
ip stats show of one device and group|ip|stats show dev d0 group link|json
ip stats show of one device|ip|stats show dev d0|json
ip l2tp show tunnel of one id|ip|l2tp show tunnel tunnel_id 1|json
ip l2tp show session of one id|ip|l2tp show session tunnel_id 1 session_id 2|json
ip macsec show of one device|ip|macsec show ms0|json
ip tuntap show|ip|tuntap show|json
ip tunnel show of one name|ip|tunnel show gre1|json
ip mroute show|ip|mroute show|json
ip sr tunsrc show|ip|sr tunsrc show|json
ip sr hmac show|ip|sr hmac show|json
ip ioam namespace show|ip|ioam namespace show|json
ip vrf show|ip|vrf show|json
ip vrf show of one name|ip|vrf show vrf1|json
ip tcp_metrics show|ip|tcp_metrics show|json
ip tcp_metrics show of one address|ip|tcp_metrics show 127.0.0.1|json
ip netconf show|ip|netconf show|json
ip -4 netconf show of one device|ip|-4 netconf show dev d0|json
ip -6 netconf show of one device|ip|-6 netconf show dev d0|json
ip netconf show of one device, no family|ip|netconf show dev d0|json
bridge link show of one port|bridge|link show dev p0|json
bridge fdb get|bridge|fdb get 02:00:00:00:0a:01 dev p0 master|json
bridge fdb get in a vxlan device|bridge|fdb get 02:00:00:00:0b:01 dev vx0 self|json
bridge fdb show of one device|bridge|fdb show dev p0|json
bridge mdb get|bridge|mdb get dev br0 grp 239.1.1.1 vid 1|json
bridge mdb show of one device|bridge|mdb show dev br0|json
bridge vlan show of one device|bridge|vlan show dev p0|json
bridge vlan tunnelshow of one device|bridge|vlan tunnelshow dev p0|json
bridge vlan global show of one device|bridge|vlan global show dev br0|json
bridge vni show of one device|bridge|vni show dev vx1|json
bridge -d vlan show of one vid|bridge|-d vlan show dev p0 vid 10|json
tc qdisc show of one device|tc|qdisc show dev d0|json
tc qdisc show of one handle|tc|qdisc show dev d0 handle 1:|json
tc class show of one class|tc|class show dev d0 classid 1:1|json
tc filter show of one device|tc|filter show dev d0|json
tc filter get|tc|filter get dev d0 parent 1: pref 5 handle 0x1 protocol ip matchall|json
tc chain show of one device|tc|chain show dev d0 ingress|json
tc chain get|tc|chain get dev d0 ingress chain 3|json
tc actions get|tc|actions get action gact index 7|json
tc actions list|tc|actions list action gact|json
genl ctrl list|genl|ctrl list|json
genl ctrl get of one family|genl|ctrl get name nlctrl|json
genl ctrl policy of one family|genl|ctrl policy name nlctrl|json
'

setup
while IFS='|' read -r desc tool args want; do
	[ -z "$desc" ] && continue
	case $tool in ip) bin=$ip ;; bridge) bin=$bridge ;; tc) bin=$tc ;; genl) bin=$genl ;; esac
	read -ra a <<< "$args"
	out=$("$bin" -j "${a[@]}" 2>/tmp/sweep.err); rc=$?
	if [ -z "$out" ]; then got=empty
	elif printf '%s' "$out" | jq -e . >/dev/null 2>&1; then got=json
	else got=text; fi
	if [ "$got" = "$want" ]; then pass=$((pass+1)); v=PASS; else fail=$((fail+1)); v=FAIL; fi
	printf '%s  %-48s rc=%s got=%s  [%s -j %s]\n' "$v" "$desc" "$rc" "$got" "$tool" "$args"
	if [ "$v" = FAIL ]; then
		printf '      stdout: %s\n' "$(printf '%s' "$out" | head -c 100 | tr '\n' ' ')"
		printf '      stderr: %s\n' "$(head -c 160 /tmp/sweep.err | tr '\n' ' ')"
	fi
done <<EOT
$rows
EOT
echo "rows: $((pass+fail))  pass: $pass  fail: $fail"
