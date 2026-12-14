#!/bin/sh
# wide.sh TCDIR : -s dump of many kinds; flag xstats lines in column 0 and blank lines
T=$1
$T/ip/ip link set lo up
while read -r k; do
	if ! $T/tc/tc qdisc add dev lo root handle 1: $k 2>/dev/null; then echo "## $k : UNAVAILABLE"; continue; fi
	echo "## $k"
	$T/tc/tc -s qdisc show dev lo | cat -A | awk 'NR>1 && !/^ /{print "   COL0/BLANK: " $0}'
	$T/tc/tc qdisc del dev lo root
done <<EOL
pfifo
bfifo
pfifo_fast
red limit 100k min 10k max 30k avpkt 1000 burst 20
gred setup vqs 4 default 1 grio
choke limit 100 min 10 max 30 avpkt 1000 burst 20 bandwidth 10mbit
sfq
sfq limit 100 min 10k max 30k avpkt 1000 burst 20 redflowlimit 100k probability 0.02
sfb
codel
fq_codel
fq
pie
fq_pie
hhf
cake
dualpi2
skbprio
htb
hfsc
drr
qfq
ets bands 3 strict 1 quanta 1000 2000
prio
tbf rate 1mbit burst 10k latency 10ms
netem delay 1ms
cbs idleslope 1000 sendslope -9000 hicredit 10 locredit -10
etf clockid CLOCK_TAI delta 1000
plug
multiq
EOL
