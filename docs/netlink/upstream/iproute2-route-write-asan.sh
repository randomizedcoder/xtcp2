#!/bin/sh
# RT1 under AddressSanitizer: iproute2 7.2.0 (nixpkgs) built with
# -fsanitize=address, run in a throwaway user+net namespace
# (iproute2-route-write.md, RT1). The build is the one in
# iproute2-neigh-nexthop-write-asan.sh. Run:
#
#   unshare -rn sh iproute2-route-write-asan.sh <out>/bin/ip
#
# The dummy module must already be loaded on the host.
set -u
IP=$1
export ASAN_OPTIONS=detect_leaks=0:abort_on_error=0
$IP link add d0 type dummy && $IP link set d0 up && $IP addr add 192.0.2.10/24 dev d0
hops() { i=0; while [ $i -lt "$1" ]; do printf 'nexthop dev d0 '; i=$((i+1)); done; }
for n in 511 512 520; do
	echo "== RT1: ip route add 198.51.100.0/24 + $n x 'nexthop dev d0'"
	# shellcheck disable=SC2046
	$IP route add 198.51.100.0/24 $(hops "$n"); echo "rc=$?"
done
