# fu1.sh UBSAN_TREE PLAIN_TREE : probe the tc float-to-int follow-up sites
U=$1/tc/tc; P=$2/tc/tc; IP=$2/ip/ip
$IP link set lo up
q(){ # qdisc add with ubsan build, then show with plain build
  out=$($U qdisc add dev lo root "$@" 2>&1); rc=$?
  echo "== tc qdisc add dev lo root $*"
  echo "   rc=$rc $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150 | tr '\n' '|')"
  echo "$out" | grep -v 'runtime error' | head -2 | sed 's/^/   msg: /'
  [ $rc = 0 ] && { $P qdisc show dev lo | sed 's/^/   show: /'; $U qdisc show dev lo 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150 | sed 's/^/   show-ubsan: /'; }
  $P qdisc del dev lo root 2>/dev/null
}
echo "### tbf latency (q_tbf.c:211)"
q tbf rate 1mbit burst 10k latency 50ms
q tbf rate 4gbit burst 10k latency 8s
q tbf rate 4gbit burst 10k latency 9s
q tbf rate 4gbit burst 10k latency 4000s
q tbf rate 100gbit burst 10k latency 1s
q tbf rate 10gbit burst 10k latency 4s
echo "### red family probability"
R="limit 100k min 10k max 30k avpkt 1000 burst 20"
for p in 0.02 0.999 1 1.0001 2 1e30 -0.5 nan inf 0; do q red $R probability $p; done
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability -0.5
q red limit 100k min 30k max 30k avpkt 1000 burst 40 probability nan
for p in 0.02 1 5 nan; do q sfq redflowlimit 100k min 10k max 30k avpkt 1000 burst 20 probability $p; done
for p in 0.02 1 7 nan; do q choke limit 1000 min 100 max 300 avpkt 1000 burst 200 probability $p; done
echo "### gred"
$P qdisc add dev lo root gred setup vqs 2 default 0
for p in 0.02 1 3 nan; do
  out=$($U qdisc change dev lo root gred limit 100k min 10k max 30k avpkt 1000 burst 20 vq 1 probability $p 2>&1); echo "== gred probability $p rc=$? $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150)"; echo "$out" | grep -v 'runtime error\|GRED: set' | head -1
  $P qdisc show dev lo | grep -o 'vq 1.*probability [^ ]*' | sed 's/^/   show: /'
done
$P qdisc del dev lo root
echo "### hfsc"
$P qdisc add dev lo root handle 1: hfsc default 1
h(){ out=$($U class add dev lo parent 1: classid 1:5 hfsc "$@" 2>&1); rc=$?
  echo "== hfsc $*"; echo "   rc=$rc $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150 | tr '\n' '|')"
  echo "$out" | grep -v 'runtime error' | head -2 | sed 's/^/   msg: /'
  [ $rc = 0 ] && $P class show dev lo | sed 's/^/   show: /'; $P class del dev lo classid 1:5 2>/dev/null; }
h sc umax 1500b dmax 10ms rate 1mbit
h sc umax 4000mb dmax 1us rate 1bit
h sc umax 5000b dmax 1us rate 1mbit
h sc umax 10kb dmax 100ms rate 1mbit
h sc umax 4kb dmax 100ms rate 1mbit
h sc umax 1500b dmax 1ms rate 100mbit
h sc rate 0bit
h sc umax 1500b dmax 10ms rate 0bit
h sc dmax 10ms rate 0bit
h sc m1 0 d 5000s m2 1mbit
$P qdisc del dev lo root
echo "### htb / tbf print (burst over 4 GiB)"
$P qdisc add dev lo root handle 1: htb
$U class add dev lo parent 1: classid 1:1 htb rate 100gbit burst 5gb cburst 6gb 2>&1 | grep 'runtime error' | cut -c1-150
$P class show dev lo; $P -d class show dev lo; $P -j class show dev lo
$U -s class show dev lo 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150
$P qdisc del dev lo root
q tbf rate 100gbit burst 5gb limit 10k
q tbf rate 100gbit burst 5gb peakrate 200gbit mtu 5gb limit 10k
q tbf rate 1bit burst 10k limit 4gb
