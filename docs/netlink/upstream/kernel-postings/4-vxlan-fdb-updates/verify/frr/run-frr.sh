# run-frr.sh: FRR 10.7.1 (nixpkgs) EVPN over a VXLAN device without external mode.
# Two VTEPs in namespaces on one kernel. Table rows: description, expected, got.
export PATH=/nix/store/x9l28hzxsfhq1mql2qa40k68c50ammav-net-tools-2.10/bin:/nix/store/x9l28hzxsfhq1mql2qa40k68c50ammav-net-tools-2.10/sbin:/nix/store/3i5qnvhsy1ncg0x4dgzw05il16r2r6ff-iputils-20250605/bin:/nix/store/gp92bhb3jlc4b94j8fnsphwvd4362l99-netsniff-ng-0.6.9/bin:/nix/store/gp92bhb3jlc4b94j8fnsphwvd4362l99-netsniff-ng-0.6.9/sbin:/nix/store/aj08b694apkc1jay2akywym9ghlailf5-procps-4.0.7/bin:/nix/store/aj08b694apkc1jay2akywym9ghlailf5-procps-4.0.7/sbin:/nix/store/jxdnij4jwgrf4hm8lys7ljaj86vx20b1-socat-1.8.1.3/bin:/nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/bin:/nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/sbin:/nix/store/5sgjjiqn90zmvlvlgadw7ss00nn3hpjb-gnugrep-3.12/bin:/nix/store/x275j18p7dx6kv7vfj45saapbhbljia4-gnused-4.10/bin:/nix/store/6jw5614njszmn5v325j9lq1fwp4p6lyx-gawk-5.4.1/bin:/nix/store/8x4c8zah3fbnyckaic4sskjbw7d2y98n-util-linux-2.42.4-bin/bin:/nix/store/8x4c8zah3fbnyckaic4sskjbw7d2y98n-util-linux-2.42.4-bin/sbin:/nix/store/2349jkizd417cgx1w4bb22cplqr4yzbk-tcpdump-4.99.7/bin:/nix/store/dknrm8yzqy9dgs9wlbr16gn5pmbl9gc1-iptables-1.8.13/bin:/nix/store/dknrm8yzqy9dgs9wlbr16gn5pmbl9gc1-iptables-1.8.13/sbin:/nix/store/jv5kdlkwx0l8a7jdpg21g934ff30s319-which-2.25/bin:/nix/store/5zsc280i2i7bqgjn7kln87w1ss6li22f-findutils-4.11.0/bin:/nix/store/bya4ansy58az5133kryqp2cvrxbnz8qy-python3-3.14.10/bin:/nix/store/l61b7akyg90i6fnw96spap7s44cv4k12-kmod-31/bin:/nix/store/l61b7akyg90i6fnw96spap7s44cv4k12-kmod-31/sbin:/nix/store/jcfp7ykkgcc3k0dda8j0km7ma0viaizh-diffutils-3.12/bin:$PATH
FRR=/nix/store/pqpv5fn6syjz0am7ifsv9rrmf10zhyv7-frr-10.7.1
pass=0; fail=0
row() { # description expected got
	if [ "$2" = "$3" ]; then r=PASS; pass=$((pass+1)); else r=FAIL; fail=$((fail+1)); fi
	printf '%s %-62s expected: %-8s got: %s\n' "$r" "$1" "$2" "$3"
}
waitfor() { # seconds command...
	n=$1; shift
	while [ $n -gt 0 ]; do "$@" >/dev/null 2>&1 && return 0; sleep 1; n=$((n-1)); done
	return 1
}
mkdir -p /etc /var/run/frr /var/lib/frr /var/tmp/frr /var/log/frr /run/frr
printf 'root:x:0:0:root:/:/bin/sh\nfrr:x:100:100:frr:/:/bin/sh\n' > /etc/passwd
printf 'root:x:0:\nfrr:x:100:\nfrrvty:x:101:frr,root\n' > /etc/group
echo "=== frr: $($FRR/libexec/frr/zebra --version | head -1)"

H1=02:00:00:00:01:01; H2=02:00:00:00:02:02
for i in 1 2; do
	ip netns add pe$i; ip netns add h$i
	ip -n pe$i link set lo up
done
ip link add u1 netns pe1 type veth peer name u2 netns pe2
for i in 1 2; do
	ip -n pe$i addr add 10.0.0.$i/24 dev u$i; ip -n pe$i link set u$i up
	ip -n pe$i link add br100 type bridge
	ip -n pe$i link set br100 up
	ip -n pe$i link add vxlan100 type vxlan id 100 dstport 4789 local 10.0.0.$i nolearning
	ip -n pe$i link set vxlan100 master br100
	ip -n pe$i link set vxlan100 up
	ip -n pe$i link add acc type veth peer name eth0 netns h$i
	ip -n pe$i link set acc master br100; ip -n pe$i link set acc up
	eval mac=\$H$i
	ip -n h$i link set eth0 address $mac
	ip -n h$i addr add 192.168.100.$i/24 dev eth0; ip -n h$i link set eth0 up
done
echo "# ip -d link show vxlan100 (pe1)"; ip -n pe1 -d link show vxlan100 | grep -o 'vxlan id [0-9]*.*nolearning' | cut -c1-80
ip -n pe1 -d link show vxlan100 | grep -c external | sed 's/^/# "external" in the link details: /'

for i in 1 2; do
	d=/tmp/frr-pe$i; mkdir -p $d; j=$((3-i))
	printf 'log file %s/zebra.log debugging\ndebug zebra vxlan\ndebug zebra kernel\ndebug zebra dplane\ndebug zebra kernel msgdump send\n' $d > $d/zebra.conf
	cat > $d/bgpd.conf <<CONF
log file $d/bgpd.log
router bgp 65000
 bgp router-id 10.0.0.$i
 no bgp default ipv4-unicast
 neighbor 10.0.0.$j remote-as 65000
 neighbor 10.0.0.$j timers 1 3
 neighbor 10.0.0.$j timers connect 1
 address-family l2vpn evpn
  neighbor 10.0.0.$j activate
  advertise-all-vni
 exit-address-family
CONF
	zargs="--log file:$d/zebra.log --log-level debug -f $d/zebra.conf -i $d/zebra.pid -z $d/zserv.api --vty_socket $d -u root -g root"
	ip netns exec pe$i $FRR/libexec/frr/zebra $zargs > $d/zebra.out 2>&1 &
	waitfor 20 test -S $d/zserv.api || echo "zebra pe$i: no zserv socket"
	ip netns exec pe$i $FRR/libexec/frr/bgpd -f $d/bgpd.conf -i $d/bgpd.pid -z $d/zserv.api \
		--vty_socket $d -u root -g root > $d/bgpd.out 2>&1 &
done
vt() { ns=$1; shift; ip netns exec $ns $FRR/bin/vtysh --vty_socket /tmp/frr-$ns "$@" 2>&1; }
estab() { vt pe1 -d bgpd -c 'show bgp l2vpn evpn summary' | grep -E '^10\.0\.0\.2 .* [0-9]+ +[0-9]+ +(N/A|[A-Za-z0-9-]+)?$' | awk '{print $(NF-2)}' | grep -qE '^[0-9]+$'; }
waitfor 40 estab
vt pe1 -d bgpd -c 'show bgp l2vpn evpn summary' | grep -E '^Neighbor|^10\.0\.0\.2'
row "BGP EVPN session pe1-pe2 established" yes "$(estab && echo yes || echo no)"

flood() { ip netns exec $1 bridge fdb show dev vxlan100 | grep -c "^00:00:00:00:00:00 dst $2 "; }
waitfor 20 test "$(flood pe1 10.0.0.2)" = 1
row "pe1: flood entry (all-zero MAC) to 10.0.0.2 on vxlan100" 1 "$(flood pe1 10.0.0.2)"
row "pe2: flood entry (all-zero MAC) to 10.0.0.1 on vxlan100" 1 "$(flood pe2 10.0.0.1)"

ip netns exec h1 ping -c 3 -i 0.3 -W 1 192.168.100.2 > /tmp/ping1.txt 2>&1
rmac() { ip netns exec $1 bridge fdb show dev vxlan100 | grep -c "^$2 dst $3 self"; }
waitfor 20 test "$(rmac pe2 $H1 10.0.0.1)" = 1
waitfor 20 test "$(rmac pe1 $H2 10.0.0.2)" = 1
row "pe2: remote MAC of h1 installed to 10.0.0.1" 1 "$(rmac pe2 $H1 10.0.0.1)"
row "pe1: remote MAC of h2 installed to 10.0.0.2" 1 "$(rmac pe1 $H2 10.0.0.2)"
row "pe2: bridge fdb get of that MAC on vxlan100" found "$(ip netns exec pe2 bridge fdb get $H1 dev vxlan100 self >/dev/null 2>&1 && echo found || echo 'not found')"
r=$(ip netns exec h1 ping -c 3 -i 0.3 -W 1 192.168.100.2 2>&1 | sed -n 's/.* \([0-9]*\) packets received.*/\1/p; s/.* \([0-9]*\) received.*/\1/p' | head -1)
row "h1 pings h2 across the VXLAN, replies of 3" 3 "$r"
echo "# bridge fdb show dev vxlan100 (pe2)"; ip netns exec pe2 bridge fdb show dev vxlan100 | sed 's/^/  /'

ip -n pe1 link del acc
waitfor 20 test "$(rmac pe2 $H1 10.0.0.1)" = 0
row "pe2: remote MAC of h1 removed after h1's port is deleted" 0 "$(rmac pe2 $H1 10.0.0.1)"

ip -n pe2 link set u2 down; sleep 5
waitfor 20 test "$(flood pe1 10.0.0.2)" = 0
row "pe1: flood entry removed after the BGP session drops" 0 "$(flood pe1 10.0.0.2)"

echo "--- what zebra on pe1 says it sent for vxlan100 (its debug log)"
grep -hoE 'Tx RTM_(NEW|DEL)NEIGH family bridge IF vxlan100.*' /tmp/frr-pe1/zebra.log | sed 's/([0-9]*)//' | sort | uniq -c | sed 's/^/  /'
echo "--- zebra log: vxlan lines and kernel errors (pe1)"
grep -cE 'flood list for VNI 100' /tmp/frr-pe1/zebra.log | sed 's/^/flood list lines for VNI 100: /'
e=$(cat /tmp/frr-pe1/zebra.log /tmp/frr-pe2/zebra.log | grep -iE 'src vni|error' | grep -iE 'NEIGH|src vni' | grep -vc 'No such file or directory')
row "zebra logs: neighbour requests refused, except not-found on delete" 0 "$e"
cat /tmp/frr-pe1/zebra.log /tmp/frr-pe2/zebra.log | grep -iE 'src vni|error' | grep -iE 'NEIGH|src vni' | sed 's/^[^]]*\] *//; s/seq=.*//' | sort | uniq -c | head -6 | cut -c1-260 | sed 's/^/  /'
echo "--- rows passed: $pass, failed: $fail"
