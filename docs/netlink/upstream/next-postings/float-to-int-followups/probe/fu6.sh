U=$1/tc/tc; P=$2/tc/tc; $2/ip/ip link set lo up
$P qdisc add dev lo root handle 1: htb
$U class add dev lo parent 1: classid 1:1 htb rate 100gbit burst 5gb 2>&1 | cut -c1-150 | head -3
$U class add dev lo parent 1: classid 1:2 htb rate 1gbit burst 5gb 2>&1 | cut -c1-150 | head -3
$P class show dev lo; $U -d class show dev lo 2>&1 | grep 'runtime error' | cut -c1-150
