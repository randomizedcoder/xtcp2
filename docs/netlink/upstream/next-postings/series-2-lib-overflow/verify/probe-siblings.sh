TC=$1/tc/tc; IP=$1/ip/ip; $IP link set lo up
p(){ out=$($TC "$@" 2>&1); rc=$?; echo "rc=$rc [$*] $(echo "$out" | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error[^|]*' | cut -c1-110 | tr '\n' '|')$(echo "$out" | grep -v 'runtime error' | grep -iv '^ *[0-9a-f ]*$\|\^' | head -1 | cut -c1-60)"; $TC qdisc del dev lo root 2>/dev/null; }
p qdisc add dev lo root tbf rate 1bit burst 10k latency 4000s
p qdisc add dev lo root tbf rate 4gbit burst 10k latency 4000s
p qdisc add dev lo root tbf rate 1bit burst 4000mb limit 10k
p qdisc add dev lo root tbf rate 8bit burst 100mb limit 10k
p qdisc add dev lo root red limit 100k min 10k max 30k avpkt 1000 burst 20 probability 1
p qdisc add dev lo root red limit 100k min 10k max 30k avpkt 1000 burst 20 probability 2
p qdisc add dev lo root red limit 100k min 10k max 30k avpkt 1000 burst 20 probability nan
p qdisc add dev lo root sfq redflowlimit 100k min 10k max 30k avpkt 1000 burst 20 probability 5
p qdisc add dev lo root choke limit 1000 min 100 max 300 avpkt 1000 burst 200 probability 7
p qdisc add dev lo root netem loss 200%
p qdisc add dev lo root netem loss nan%
p qdisc add dev lo root sfb increment 5 decrement nan
p qdisc add dev lo root dualpi2 alpha 1e30
p qdisc add dev lo root dualpi2 l4s_ect coupling_factor 2 step_thresh 1e30ms
p qdisc add dev lo root dualpi2 classic_protection 1e30%
p qdisc add dev lo root handle 1: hfsc default 1
$TC class add dev lo parent 1: classid 1:1 hfsc sc umax 4000mb dmax 1us rate 1bit 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-120
$TC class add dev lo parent 1: classid 1:2 hfsc sc umax 1b dmax 4000s rate 1bit 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-120
$TC qdisc del dev lo root
$TC qdisc add dev lo root handle 1: htb; $TC class add dev lo parent 1: classid 1:1 htb rate 1bit burst 4000mb 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-120; $TC -s class show dev lo 2>&1 | grep -o '[a-z_0-9]*\.c:[0-9]*:[0-9]*: runtime error.*' | cut -c1-120
