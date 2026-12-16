#!/bin/sh
# Four bridge vni repro cases. Usage: sh repro.sh <iproute2-tree>
#
# The tree argument needs ASan builds of bridge/bridge and ip/ip. Note the
# write past req happens in addattr_nest_end (lib/libnetlink.c), so lib/
# must be instrumented too -- build the whole tree, not just bridge:
#   git worktree add <tree> ee771593 && cd <tree> && ./configure && \
#   nix shell nixpkgs#bison nixpkgs#flex -c sh -c 'make -j8 \
#     CCOPTS="-fsanitize=address -g -O1" \
#     LDFLAGS="-fsanitize=address -Wl,-export-dynamic" \
#     CONF_ETC_DIR=<etc-dir> SYSCONF_ETC_DIR=<etc-dir>'
#
# Cases: 1 the 91-vni write past req (B110; items 84-90 go out as empty
# nests and the kernel refuses them, 91+ also writes past the buffer),
# 2 the 84-vni empty-nest request, 3 the same long list with no device
# (the parse runs before the lookup), 4 a short list that must keep
# working. Stock run: ee771593. Fixed run: ee771593 + the patch.
# bridge vni repro cases: $1 = iproute2 tree (with bridge/bridge and ip/ip,
# ASan builds). B110: parse_vni_filter appends one nest per vni, ignores the
# addattr returns, and bounds its children by 1024 against a 1048-byte req.
# Past 1024 the entries go out as empty nests (the kernel refuses the request
# with EINVAL); once the message is full the failed nest returns one past req
# and addattr_nest_end writes 2 bytes past the stack buffer.
#
# Build recipe (the write is in addattr_nest_end, so lib/ must be
# instrumented too): ./configure && nix shell nixpkgs#bison nixpkgs#flex \
#   -c sh -c 'make -j8 CCOPTS="-fsanitize=address -g -O1" \
#   LDFLAGS="-fsanitize=address -Wl,-export-dynamic" \
#   CONF_ETC_DIR=<etc> SYSCONF_ETC_DIR=<etc>'
unshare -Urmn sh -c '
  BR="'"$1"'/bridge/bridge"; IP="'"$1"'/ip/ip"
  export ASAN_OPTIONS=detect_leaks=0
  $IP link set lo up
  $IP link add d0 type dummy 2>/dev/null
  $IP link set d0 up
  $IP link add vx0 type vxlan external vnifilter dstport 4789 2>/dev/null
  $IP link set vx0 up

  echo "--- case 1: 91 vnis (B110: the write past req) ---"
  $BR vni add dev vx0 vni $(seq -s, 100 190) > /tmp/vni-case.out 2>&1
  rc=$?; echo "rc=$rc (1 = the ASan abort below; 134 without ASan)"
  echo "addattr errors: $(grep -c "addattr_l ERROR" /tmp/vni-case.out)"
  grep -m2 -E "WRITE of size|SUMMARY: AddressSanitizer" /tmp/vni-case.out

  echo "--- case 2: 84 vnis (B110: empty nests, kernel EINVAL) ---"
  $BR vni add dev vx0 vni $(seq -s, 100 183) > /tmp/vni-case.out 2>&1
  rc=$?; echo "rc=$rc"; grep -m1 -E "Invalid argument|Failed to build" /tmp/vni-case.out

  echo "--- case 3: 91 vnis, no device (parse runs before the lookup) ---"
  $BR vni add dev nosuch vni $(seq -s, 100 190) > /tmp/vni-case.out 2>&1
  rc=$?; echo "rc=$rc"; grep -m1 -E "WRITE of size|SUMMARY: AddressSanitizer|Cannot find vxlan" /tmp/vni-case.out

  echo "--- case 4: 10 vnis (must keep working) ---"
  $BR vni add dev vx0 vni $(seq -s, 100 109) > /tmp/vni-case.out 2>&1
  rc=$?; echo "rc=$rc"
  $BR vni show dev vx0 2>/dev/null | head -4
'
