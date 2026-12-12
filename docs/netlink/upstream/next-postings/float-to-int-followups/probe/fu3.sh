P=$1/tc/tc; IP=$1/ip/ip
$IP link set lo up
q(){ out=$($P qdisc add dev lo root "$@" 2>&1); rc=$?
  printf '%-95s rc=%s %s\n' "$*" $rc "$([ $rc = 0 ] && $P -d qdisc show dev lo | grep -o 'probability [^ ]*\|Plog [0-9]*\|lat [^ ]*\|limit [^ ]* $' | tail -1 | tr '\n' ' ')$(echo "$out" | grep -v 'set bandwidth\|set burst' | head -1)"
  $P qdisc del dev lo root 2>/dev/null; }
R="limit 100k min 10k max 30k avpkt 1000 burst 20"
for p in 0.999 1 1.25 1.5 2 1e30 inf; do q red $R probability $p; done
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability -0.25
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability nan
for p in 1 1.5 5; do q sfq redflowlimit 100000 min 10000 max 30000 avpkt 1000 burst 20 probability $p; done
for p in 1 1.5 7; do q choke limit 1000 bandwidth 10mbit min 100 max 300 avpkt 1000 burst 200 probability $p; done
q tbf rate 100gbit burst 10k latency 1s
q tbf rate 10gbit burst 10k latency 4s
q tbf rate 4gbit burst 10k latency 9s
q tbf rate 4gbit burst 10k latency 4000s
$P -r qdisc add dev lo root tbf rate 100gbit burst 10k latency 1s; $P -r qdisc show dev lo; $P qdisc del dev lo root
$P qdisc add dev lo root handle 1: hfsc default 1
h(){ out=$($P class add dev lo parent 1: classid 1:5 hfsc "$@" 2>&1); rc=$?
  printf '%-60s rc=%s %s\n' "hfsc $*" $rc "$([ $rc = 0 ] && $P class show dev lo classid 1:5 | grep -o 'sc .*')$out"; $P class del dev lo classid 1:5 2>/dev/null; }
h sc umax 4kb dmax 100ms rate 1mbit
h sc umax 10kb dmax 100ms rate 1mbit
h sc umax 64kb dmax 1s rate 1mbit
h sc umax 5000b dmax 1us rate 1mbit
h sc rate 0bit
h rt rate 0bit
h ls rate 0bit
h ul rate 0bit
h sc m1 0 d 0 m2 0
