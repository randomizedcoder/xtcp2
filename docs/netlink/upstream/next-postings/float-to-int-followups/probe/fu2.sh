U=$1/tc/tc; P=$2/tc/tc; IP=$2/ip/ip; UIP=$1/ip/ip
$IP link set lo up
q(){ out=$($U qdisc add dev lo root "$@" 2>&1); rc=$?
  echo "== $*"
  echo "   rc=$rc $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150 | tr '\n' '|')$(echo "$out" | grep -v 'runtime error\|set bandwidth\|set burst' | head -1)"
  [ $rc = 0 ] && $P -d qdisc show dev lo | grep -o 'probability [^ ]*\|Plog [0-9]*' | tr '\n' ' ' | sed 's/^/   show: /; s/$/\n/'
  $P qdisc del dev lo root 2>/dev/null; }
R="limit 100k min 10k max 30k avpkt 1000 burst 20"
for p in 0.02 0.5 0.999 1 1.25 1.5 2 1e30 inf; do q red $R probability $p; done
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability -0.25
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability nan
for p in 0.02 1 1.5 5 nan -0.5; do q sfq redflowlimit 100000 min 10000 max 30000 avpkt 1000 burst 20 probability $p; done
for p in 0.02 1 1.5 7 nan -0.5; do q choke limit 1000 bandwidth 10mbit min 100 max 300 avpkt 1000 burst 200 probability $p; done
echo "### gred"
$P qdisc add dev lo root gred setup vqs 2 default 0
for p in 0.02 1 1.5 3 nan; do
  out=$($U qdisc change dev lo root gred limit 100k min 10k max 30k avpkt 1000 burst 20 vq 1 probability $p 2>&1); echo "== gred probability $p rc=$? $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150)$(echo "$out" | grep -v 'runtime error\|GRED: set' | head -1)"
  $P -d qdisc show dev lo | grep -o 'vq 1 .*' | grep -o 'probability [^ ]*\|Plog [0-9]*' | tr '\n' ' '; echo
done
$P qdisc del dev lo root
echo "### htb"
$P qdisc add dev lo root handle 1: htb
$U class add dev lo parent 1: classid 1:1 htb rate 100gbit burst 5gb cburst 6gb 2>&1 | cut -c1-150
$U class add dev lo parent 1: classid 1:1 htb rate 100gbit burst 3gb cburst 3gb 2>&1 | cut -c1-150
$P class show dev lo; $U class show dev lo 2>&1 | grep 'runtime error' | cut -c1-150
$P qdisc del dev lo root
echo "### tbf burst at rate >= 2^32 B/s"
for b in 1gb 3gb 5gb; do $P qdisc add dev lo root tbf rate 100gbit burst $b limit 10k; $P qdisc show dev lo; $P qdisc del dev lo root; done
$P qdisc add dev lo root tbf rate 30gbit burst 5gb limit 10k; $P qdisc show dev lo; $P qdisc del dev lo root
echo "### can"
$IP link add vcan0 type vcan; echo "vcan rc=$?"
for sp in 0.875 5e6 -1 nan 1e30; do out=$($UIP link set vcan0 type can bitrate 500000 sample-point $sp 2>&1); echo "== sample-point $sp rc=$? $(echo "$out" | cut -c1-170 | head -2 | tr '\n' '|')"; done
$IP link add vxcan0 type vxcan 2>&1 | head -1
