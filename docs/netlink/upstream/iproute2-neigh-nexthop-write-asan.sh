#!/bin/sh
# NB5 and NH6 under AddressSanitizer: iproute2 7.2.0 (nixpkgs) built with
# -fsanitize=address, run in a throwaway user+net namespace
# (iproute2-neigh-nexthop-write.md, NB5 and NH6). Build and run:
#
#   nix build --print-out-paths --impure --expr 'let p = (builtins.getFlake "git+file:///path/to/xtcp2").inputs.nixpkgs.legacyPackages.x86_64-linux;
#     in p.iproute2.overrideAttrs (o: { pname = "iproute2-asan"; hardeningDisable = ["fortify"]; doCheck = false;
#     env = (o.env or {}) // { NIX_CFLAGS_COMPILE = "-fsanitize=address -fno-omit-frame-pointer -g -O1";
#     NIX_CFLAGS_LINK = "-fsanitize=address"; ASAN_OPTIONS = "detect_leaks=0"; }; })'
#   unshare -rn sh iproute2-neigh-nexthop-write-asan.sh <out>/bin/ip
#
# The dummy module must already be loaded on the host.
set -u
IP=$1
export ASAN_OPTIONS=detect_leaks=0:abort_on_error=0
$IP link add d0 type dummy && $IP link set d0 up && $IP addr add 192.0.2.10/24 dev d0
echo "== NB5: ip neigh add 192.0.2.9 lladdr <21 groups> dev d0"
$IP neigh add 192.0.2.9 lladdr 0a:0b:0c:0d:0e:0f:10:11:12:13:14:15:16:17:18:19:1a:1b:1c:1d:1e dev d0; echo "rc=$?"
i=1; while [ $i -le 126 ]; do $IP nexthop add id $i via 192.0.2.1 fdb; i=$((i+1)); done
G=$(seq -s/ 1 126)
echo "== NH6: ip nexthop add id 1000 fdb group 1/../126 type resilient buckets 128"
$IP nexthop add id 1000 fdb group $G type resilient buckets 128; echo "rc=$?"
