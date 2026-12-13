IP=$1; N=${2:-250}
$IP link add d0 type dummy; $IP link set d0 up; $IP addr add 10.0.0.1/16 dev d0
nh=""
i=2; while [ $i -lt $((N+2)) ]; do nh="$nh nexthop via 10.0.$((i/250)).$((i%250+1)) dev d0"; i=$((i+1)); done
$IP route add 198.51.100.0/24 $nh; echo add rc=$?
$IP route add 198.51.99.0/24 dev d0; $IP route add 198.51.101.0/24 dev d0
$IP route show root 198.51.0.0/16 | grep -c .
$IP route flush root 198.51.0.0/16; echo flush rc=$?
$IP route show root 198.51.0.0/16 | grep -c .
