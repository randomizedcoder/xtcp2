#!/bin/sh
# nic-host.sh: run the VXLAN source VNI checks on this host's kernel with the
# two cabled ConnectX-4 Lx ports as the underlay.  Run as root:
#     sudo sh nic-host.sh
# What it does: creates network namespaces k3a-a, k3a-b and k3a-c, moves one
# port into each of the first two, runs example.sh (in k3a-c) and fwd.sh, and
# deletes the namespaces, which returns the ports to the host, and sets
# them up again as found (up, no address).
# It changes nothing else.  Log: nic-host.log next to this script.
PA=enp65s0f0np0
PB=enp65s0f1np1
D=$(cd "$(dirname "$0")" && pwd)
PATH=/etc/profiles/per-user/${SUDO_USER:-root}/bin:/run/current-system/sw/bin:$PATH
export PATH

[ "$(id -u)" = 0 ] || { echo "run as root"; exit 1; }
for p in $PA $PB; do
	[ -d /sys/class/net/$p ] || { echo "$p: not found"; exit 1; }
	drv=$(basename "$(readlink /sys/class/net/$p/device/driver)")
	[ "$drv" = mlx5_core ] || { echo "$p: driver is $drv, not mlx5_core"; exit 1; }
	[ -z "$(ip -o addr show dev $p | grep -v "scope link")" ] || { echo "$p: has an address other than IPv6 link-local, not touching it"; exit 1; }
	[ ! -e /sys/class/net/$p/master ] || { echo "$p: has a master, not touching it"; exit 1; }
	[ -z "$(ip -o route show dev $p)" ] || { echo "$p: has IPv4 routes, not touching it"; exit 1; }
	[ "$(cat /sys/class/net/$p/carrier 2>/dev/null)" = 1 ] || { echo "$p: no carrier, is the cable in?"; exit 1; }
done
for n in k3a-a k3a-b k3a-c; do
	[ ! -e /var/run/netns/$n ] || { echo "namespace $n exists, not touching it"; exit 1; }
done

{
echo "=== date: $(date -u +%Y-%m-%dT%H:%MZ)"
echo "=== uname: $(uname -srvm)"
echo "=== bridge: $(bridge -V)"
for p in $PA $PB; do
	echo "=== $p: $(ethtool -i $p | grep -E '^(driver|version|firmware-version|bus-info)' | tr '\n' ' ')"
done
echo "=== lspci: $(lspci -s 41:00.0 2>/dev/null)"

ip netns add k3a-c
ip netns exec k3a-c sh "$D/example.sh"
ip netns del k3a-c

echo "=== fwd.sh over $PA <-> $PB"
TCPDUMP=$(command -v tcpdump) PORT_A=$PA PORT_B=$PB bash "$D/fwd.sh"

sleep 1
# the ports were administratively up when found; put that back
ip link set $PA up; ip link set $PB up
echo "=== after: ports back on the host"
ip -br link show dev $PA
ip -br link show dev $PB
echo "=== dmesg: warnings since start (empty = none)"
dmesg | tail -200 | grep -iE 'WARNING|BUG:|Call Trace'
echo "=== end"
} 2>&1 | tee "$D/nic-host.log"
