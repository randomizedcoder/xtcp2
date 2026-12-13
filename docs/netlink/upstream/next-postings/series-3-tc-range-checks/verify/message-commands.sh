tc qdisc add dev lo root tbf rate 40gbit burst 4gb limit 10k
tc qdisc show dev lo
tc qdisc del dev lo root
tc qdisc add dev lo root red limit 400000 min 30000 max 90000 \
    avpkt 1000 bandwidth 10mbit probability 1
tc -d qdisc show dev lo
