#!/bin/sh
# run.sh TREE TESTDIR : the commands of the three commit messages, then the three testsuite files.
# Needs nc and dash in PATH.
IP=$1/ip/ip; T=$2
export ASAN_OPTIONS=detect_leaks=0
run() { echo "# ip $*"; $IP "$@"; echo "rc=$?"; }

$IP link set lo up
echo "## demo 1: vrf"
$IP link add vrf1 type vrf table 10
run vrf show vrf1
run -j vrf show vrf1
run -j vrf show
run -j vrf show nosuch
$IP link del vrf1

echo "## demo 2: tcp_metrics"
nc -l 5555 > /dev/null 2>&1 &
server=$!
sleep 0.3
echo hello | nc 127.0.0.1 5555 > /dev/null 2>&1 &
client=$!
sleep 0.3
kill $client $server 2> /dev/null
wait
run tcp_metrics show 127.0.0.1
run -j tcp_metrics show 127.0.0.1
run -j tcp_metrics show
run -j tcp_metrics show 127.0.0.9
run -j tcp_metrics delete 127.0.0.1
run -j tcp_metrics show

echo "## demo 3: netconf"
run -6 netconf show dev lo
run -j -6 netconf show dev lo
run -j -4 netconf show dev lo
run -j netconf show dev lo
run -j -6 netconf show dev nosuch

cd "$T" || exit 1
for t in tests/ip/vrf/show_json.t tests/ip/tcp_metrics/show_json.t tests/ip/netconf/show_json.t; do
	echo "## testsuite file $t"
	e=$(mktemp); o=$(mktemp); f=$(mktemp)
	IP=$IP STD_ERR=$e STD_OUT=$o ERRF=$f dash "$t"
	echo "test rc=$?"
	echo "rows failed: $(grep -c 'expected \[' "$f")"
	echo "## errf"; cat "$f"
	echo "## stderr"; cat "$e"
	rm -f "$e" "$o" "$f"
done
