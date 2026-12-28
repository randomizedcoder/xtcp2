#!/bin/sh
# run.sh IPBIN TESTDIR : demo from the commit message, then the testsuite file
IP=$1; T=$2
export ASAN_OPTIONS=detect_leaks=0
$IP link set lo up
echo "## demo"
$IP xfrm monitor nokeys &
pid=$!
sleep 1
$IP xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 enc 'cbc(aes)' 0x000102030405060708090a0b0c0d0e0f
echo "add rc=$?"
sleep 1
kill $pid
wait $pid 2>/dev/null
$IP xfrm state flush
echo "## testsuite file"
cd "$T" || exit 1
e=$(mktemp); o=$(mktemp); f=$(mktemp)
IP=$IP STD_ERR=$e STD_OUT=$o ERRF=$f dash tests/ip/xfrm/monitor_nokeys.t
echo "test rc=$?"
echo "## errf"; cat "$f"
rm -f "$e" "$o" "$f"
