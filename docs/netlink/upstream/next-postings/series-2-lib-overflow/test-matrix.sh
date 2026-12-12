#!/bin/sh
# test-matrix.sh TREE [assert] : run inside `unshare -rn`. TREE is a built iproute2 tree.
# Each row: expected (acc|rej) for the PATCHED build, a label, the command.
# With "assert", exit status is the number of rows that differ from expected.
D=$1; A=$2; TC=$D/tc/tc; IP=$D/ip/ip; bad=0
$IP link set lo up
r(){ exp=$1; what=$2; shift 2; out=$("$@" 2>&1); rc=$?
  [ $rc -eq 0 ] && got=acc || got=rej; [ $got = $exp ] && v=ok || { v=DIFF; bad=$((bad+1)); }
  echo "$v [$what] expected=$exp rc=$rc $(echo "$out" | grep -v '^ *[0-9a-f ]*$\|\^' | sed 's/.*runtime error/UBSAN/' | tr '\n' '|' | cut -c1-150)"; }
q(){ $TC qdisc show dev lo | grep -v noqueue | sed 's/qdisc \([a-z_]*\) [0-9a-f]*:/qdisc \1/; s/ seed [0-9]*//' | cut -c1-140; $TC qdisc del dev lo root 2>/dev/null; }
rt(){ $IP route show $1; $IP route del $1 2>/dev/null; }
R="red limit 100k min 10k max 30k avpkt 1000 burst 20"
N=198.51.100.0/24
r rej "1 rate64 nan" $TC qdisc add dev lo root tbf rate nan burst 10k limit 10k; q
r rej "1 rate64 1e30bit" $TC qdisc add dev lo root tbf rate 1e30bit burst 10k limit 10k; q
r rej "1 rate64 2^64 bytes/s" $TC qdisc add dev lo root tbf rate 147573952589676412928bit burst 10k limit 10k; q
r acc "1 rate64 100gbit" $TC qdisc add dev lo root tbf rate 100gbit burst 10k limit 10k; q
r rej "2 get_size burst 1e30 (message command)" $TC qdisc add dev lo root tbf rate 1mbit burst 1e30 limit 10k; q
r rej "2 get_size burst nan" $TC qdisc add dev lo root tbf rate 1mbit burst nan limit 10k; q
r acc "2 get_size burst 10k" $TC qdisc add dev lo root tbf rate 1mbit burst 10k limit 10k; q
r rej "3 get_rate 1e30" $TC qdisc add dev lo root $R bandwidth 1e30; q
r rej "3 get_rate nan" $TC qdisc add dev lo root $R bandwidth nan; q
r acc "3 get_rate UINT_MAX bytes/s" $TC qdisc add dev lo root $R bandwidth 34359738360bit; q
r acc "3 get_rate UINT_MAX+.5 bytes/s" $TC qdisc add dev lo root $R bandwidth 34359738364bit; q
r rej "3 get_rate 2^32 bytes/s" $TC qdisc add dev lo root $R bandwidth 34359738368bit; q
r acc "3 get_rate 10mbit" $TC qdisc add dev lo root $R bandwidth 10mbit; q
r rej "3 size64 mtu 1e30" $TC qdisc add dev lo root tbf rate 1mbit burst 10k limit 10k peakrate 1mbit mtu 1e30; q
r rej "3 size limit 4gb (32-bit consumer)" $TC qdisc add dev lo root tbf rate 1mbit burst 10k limit 4gb; q
r rej "3 size bfifo 5000000000 (32-bit consumer)" $TC qdisc add dev lo root bfifo limit 5000000000; q
r acc "3 size bfifo 100k" $TC qdisc add dev lo root bfifo limit 100k; q
r rej "4 time target 5000s" $TC qdisc add dev lo root fq_codel target 5000s; q
r rej "4 time target nan" $TC qdisc add dev lo root fq_codel target nan; q
r acc "4 time target 5ms" $TC qdisc add dev lo root fq_codel target 5ms; q
r acc "4 time target 4294967295.5us (truncates)" $TC qdisc add dev lo root fq_codel target 4294967295.5us; q
r rej "4 time target 4294967296us" $TC qdisc add dev lo root fq_codel target 4294967296us; q
r rej "4 time64 netem jitter 1e10s" $TC qdisc add dev lo root netem delay 1s 10000000000s; q
r acc "4 time64 netem 100ms 10ms" $TC qdisc add dev lo root netem delay 100ms 10ms; q
r rej "4 rtt rto_min 5000000s" $IP route add $N dev lo rto_min 5000000s; rt $N
r acc "4 rtt rto_min 300ms" $IP route add $N dev lo rto_min 300ms; rt $N
r rej "5 rtt 1000000s" $IP route add $N dev lo rtt 1000000s; rt $N
r acc "5 rtt 536870911ms (largest)" $IP route add $N dev lo rtt 536870911ms; rt $N
r rej "5 rtt 536870912ms" $IP route add $N dev lo rtt 536870912ms; rt $N
r acc "5 rtt raw 4294967295" $IP route add $N dev lo rtt 4294967295; rt $N
r rej "5 rttvar 2000000s" $IP route add $N dev lo rttvar 2000000s; rt $N
r acc "5 rttvar 1073741823ms (largest)" $IP route add $N dev lo rttvar 1073741823ms; rt $N
r rej "5 rttvar 1073741824ms" $IP route add $N dev lo rttvar 1073741824ms; rt $N
r acc "5 rttvar raw 4294967295" $IP route add $N dev lo rttvar 4294967295; rt $N
r acc "5 rtt 300ms rttvar 50ms" $IP route add $N dev lo rtt 300ms rttvar 50ms; rt $N
echo "$bad rows differ from expected"
[ "$A" = assert ] && exit $bad; exit 0
