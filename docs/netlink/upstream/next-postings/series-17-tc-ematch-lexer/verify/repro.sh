#!/bin/sh
# Five tc ematch repro cases. Usage: sh repro.sh <iproute2-tree>
#
# The tree argument needs a tc built with ASan and an ematch map:
#   git worktree add <tree> ee771593 && cd <tree> && ./configure && \
#   nix shell nixpkgs#bison nixpkgs#flex -c sh -c 'make -j8 \
#     CCOPTS="-fsanitize=address -g -O1" \
#     LDFLAGS="-fsanitize=address -Wl,-export-dynamic" \
#     CONF_ETC_DIR=<etc-dir> SYSCONF_ETC_DIR=<etc-dir>'
# with <etc-dir> holding an ematch_map naming cmp/nbyte/u32/meta/ipset.
# Stock run: the tree at ee771593; fixed run: the tree plus the three
# patches in this folder (rebuild: rm tc/*.o; make as above -- the tc
# Makefile does not track header dependencies).
#
# Cases: 1-2 W123 (heap write past strbuf), 3 W124 (tokens share strbuf),
# 4 W127 (endless "match argument too long"), 5 the last-word form that
# posting 18 covered (superseded by patch 3 here).
# ematch repro cases: $1 = iproute2 tree (with tc/tc and ip/ip)
#
# Invocation note: on stock trees the ematch expression must not be the last
# argument of `basic`; parse_ematch() undoes the parser's one-word look-ahead
# even when the parse hit EOF, so argv lands back on the expression and
# f_basic prints `What is "...?"`.  Cases 1-4 use a trailing flowid to keep
# the look-ahead fed; case 5 exercises the last-word form (stock: rejected,
# patched: accepted).
unshare -Urmn sh -c '
  TC="'"$1"'/tc/tc"; IP="'"$1"'/ip/ip"
  export ASAN_OPTIONS=detect_leaks=0
  $IP link set lo up
  $IP link add d0 type dummy 2>/dev/null
  $IP link set d0 up
  $TC qdisc add dev d0 ingress

  echo "--- case 1: W123 ec-104 (a 513-byte quoted run) ---"
  RUN=$(python3 -c "print(chr(65)*513)")
  $TC filter add dev d0 ingress pref 1 protocol ip handle 1 basic match "nbyte(\"$RUN\" at 0)" flowid 1:1 > /tmp/em-case.out 2>&1
  rc=$?; echo "rc=$rc"; head -12 /tmp/em-case.out

  echo "--- case 2: W123 ng-100 (escape then a run) ---"
  P1=$(python3 -c "print(chr(65)*510)")
  P2=$(python3 -c "print(chr(66)*40)")
  $TC filter add dev d0 ingress pref 1 protocol ip handle 2 basic match "nbyte(\"$P1\x41$P2\" at 0)" flowid 1:1 > /tmp/em-case.out 2>&1
  rc=$?; echo "rc=$rc"; head -8 /tmp/em-case.out

  echo "--- case 3: W124 ec-105 (two quoted tokens) ---"
  $TC filter add dev d0 ingress pref 2 protocol ip handle 3 basic match "nbyte(\"abc\" at 0) or nbyte(\"xy\" at 0)" flowid 1:1 > /tmp/em-case.out 2>&1
  rc=$?; echo "rc=$rc"; head -4 /tmp/em-case.out
  $TC filter show dev d0 ingress 2>/dev/null | grep -o "nbyte([^)]*)" | head -4

  echo "--- case 4: W127 ng-096 (first word of 8200 bytes) ---"
  BIG=$(python3 -c "print(chr(65)*8200)")
  timeout 5 $TC filter add dev d0 ingress pref 3 protocol ip handle 4 basic match "$BIG" flowid 1:1 > /tmp/em-case.out 2>&1
  rc=$?; echo "rc=$rc (124 = timed out in the endless loop)"; head -3 /tmp/em-case.out; echo "... too-long lines total: $(grep -c "match argument too long" /tmp/em-case.out)"

  echo "--- case 5: F25 (match ends the command line) ---"
  $TC filter add dev d0 ingress pref 4 protocol ip handle 5 basic match "nbyte(\"abc\" at 0)" > /tmp/em-case.out 2>&1
  rc=$?; echo "rc=$rc"; head -3 /tmp/em-case.out
'
