U=$1/tc/tc; P=$2/tc/tc; $2/ip/ip link set lo up
e(){ grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-150; }
echo "## tbf lat print"; $P qdisc add dev lo root tbf rate 1kbit burst 10k limit 1mb; $P qdisc show dev lo; $P -j qdisc show dev lo; $U qdisc show dev lo 2>&1 | e; $P qdisc del dev lo root
$P qdisc add dev lo root tbf rate 8bit burst 10k limit 100k; $P qdisc show dev lo; $U qdisc show dev lo 2>&1 | e; $P qdisc del dev lo root
echo "## red bandwidth 8bit"; for b in 8bit 1bit 100bit 1kbit; do $U qdisc add dev lo root red limit 100k min 10k max 30k avpkt 1000 burst 20 bandwidth $b 2>&1 | e; echo "bandwidth $b rc=$?"; $P -d qdisc show dev lo | grep -o 'Scell_log.*'; $P qdisc del dev lo root 2>/dev/null; done
echo "## police"; $P qdisc add dev lo ingress
$U filter add dev lo ingress matchall action police pkts_rate 0 pkts_burst 0 2>&1 | head -3 | cut -c1-150
$U filter add dev lo ingress matchall action police rate 0 burst 0 2>&1 | head -3| cut -c1-150
$U filter add dev lo ingress matchall action police rate 8bit burst 4gb 2>&1 | head -3| cut -c1-150
$U -s filter show dev lo ingress 2>&1 | e
