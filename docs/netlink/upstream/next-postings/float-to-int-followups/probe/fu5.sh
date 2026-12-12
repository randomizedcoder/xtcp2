U=$1/tc/tc; $1/ip/ip link set lo up
e(){ grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-140 | tr '\n' '|'; }
q(){ out=$($U qdisc add dev lo root "$@" 2>&1); rc=$?
  printf '%-88s rc=%s %s%s\n' "$*" $rc "$(echo "$out" | e)" "$([ $rc = 0 ] && $U -d qdisc show dev lo 2>/dev/null| grep -o 'probability [^ ]*\|Plog [0-9]*' | tail -1)$(echo "$out" | grep -v 'runtime error\|set bandwidth\|set burst' | head -1)"
  $U qdisc del dev lo root 2>/dev/null; }
R="limit 100k min 10k max 30k avpkt 1000 burst 20"
for p in 0.999 1 1.5 inf; do q red $R probability $p; done
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability -0.25
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability nan
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability 0.5
for p in 1 5; do q sfq redflowlimit 100000 min 10000 max 30000 avpkt 1000 burst 20 probability $p; done
for p in 1 7; do q choke limit 1000 bandwidth 10mbit min 100 max 300 avpkt 1000 burst 200 probability $p; done
$U qdisc add dev lo root handle 1: hfsc default 1
h(){ out=$($U class add dev lo parent 1: classid 1:5 hfsc "$@" 2>&1); rc=$?
  printf '%-52s rc=%s %s%s\n' "hfsc $*" $rc "$(echo "$out" | e)" "$([ $rc = 0 ] && $U class show dev lo classid 1:5 | grep -o 'sc .*')$(echo "$out" | grep -v 'runtime error' | head -1)"; $U class del dev lo classid 1:5 2>/dev/null; }
h sc umax 4kb dmax 100ms rate 1mbit
h sc umax 10kb dmax 100ms rate 1mbit
h sc umax 64kb dmax 1s rate 1mbit
h sc umax 5000b dmax 1us rate 1mbit
h sc umax 4000mb dmax 1us rate 1bit
h sc rate 0bit
h sc dmax 10ms rate 0bit
h sc umax 1500b dmax 10ms rate 0bit
h sc umax 4000mb dmax 4000s rate 1gbit
