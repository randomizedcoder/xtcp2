#!/bin/sh
# nic-host.sh: run the VXLAN source VNI checks on this host's kernel with the
# two cabled ConnectX-4 Lx ports as the underlay.  Run as root:
#     sudo sh nic-host.sh
# Creates three per-run namespaces, moves one port into each of the first
# two, runs example.sh in the third, runs fwd.sh on the first two, then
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
	[ -d "/sys/class/net/$p" ] || { echo "$p: not found"; exit 1; }
	drv=$(basename "$(readlink "/sys/class/net/$p/device/driver")")
	[ "$drv" = mlx5_core ] || { echo "$p: driver is $drv, not mlx5_core"; exit 1; }
	addrs=$(ip -o addr show dev "$p") || exit 1
	if printf '%s' "$addrs" | grep -qv "scope link"; then
		echo "$p: has an address other than link-local, not touching it"
		exit 1
	fi
	[ ! -e "/sys/class/net/$p/master" ] || { echo "$p: has a master, not touching it"; exit 1; }
	routes=$(ip -o route show dev "$p") || exit 1
	[ -z "$routes" ] || { echo "$p: has IPv4 routes, not touching it"; exit 1; }
	[ "$(cat "/sys/class/net/$p/carrier" 2>/dev/null)" = 1 ] || { echo "$p: no carrier, is the cable in?"; exit 1; }
done
capture=$(command -v tcpdump) || { echo "tcpdump required"; exit 1; }
example_ns=k3a-c-$$

{
echo "=== date: $(date -u +%Y-%m-%dT%H:%MZ)"
echo "=== uname: $(uname -srvm)"
echo "=== bridge: $(bridge -V)"
for p in $PA $PB; do
	echo "=== $p: $(ethtool -i "$p" | grep -E '^(driver|version|firmware-version|bus-info)' | tr '\n' ' ')"
done
echo "=== lspci: $(lspci -s 41:00.0 2>/dev/null)"

ip netns add "$example_ns" || exit 1
trap 'ip netns del "$example_ns"' EXIT
ip netns exec "$example_ns" sh "$D/example.sh" || exit 1
ip netns del "$example_ns" || exit 1
trap - EXIT

echo "=== fwd.sh over $PA <-> $PB"
rc=0
TCPDUMP=$capture PORT_A=$PA PORT_B=$PB bash "$D/fwd.sh" || rc=$?

sleep 1
# the ports were administratively up when found; put that back
ip link set $PA up || rc=1
ip link set $PB up || rc=1
echo "=== after: ports back on the host"
ip -br link show dev $PA
ip -br link show dev $PB
echo "=== dmesg: warnings since start (empty = none)"
dmesg | tail -200 | grep -iE 'WARNING|BUG:|Call Trace'
echo "=== end"
} > "$D/nic-host.log" 2>&1
cat "$D/nic-host.log"
exit "$rc"
