# s3z.sh STOCK_UBSAN PATCHED_A_UBSAN PATCHED_C_UBSAN
e(){ grep -c 'runtime error'; }
$1/ip/ip link set lo up; $1/ip/ip link add vcan0 type vcan
R="limit 100k min 10k max 30k avpkt 1000 burst 20"
for t in $1 $2; do for b in 1kbit 100bit 10mbit; do out=$($t/tc/tc qdisc add dev lo root red $R bandwidth $b 2>&1); echo "red bandwidth $b: rc=$? reports=$(echo "$out" | e) $($t/tc/tc -d qdisc show dev lo 2>/dev/null | grep -o 'Scell_log [0-9]*')"; $t/tc/tc qdisc del dev lo root 2>/dev/null; done; echo; done
for t in $1 $3; do
 for a in "alpha nan" "beta nan" "alpha 0.16 beta 3.2" "alpha -1" "alpha 1e30"; do out=$($t/tc/tc qdisc add dev lo root dualpi2 $a 2>&1); echo "dualpi2 $a: rc=$? reports=$(echo "$out" | e) $(echo "$out" | grep -v 'runtime error' | grep -v '^ *[0-9a-f ]*\^\|^ *[0-9]* |\|^ *$' | head -1) $($t/tc/tc -d qdisc show dev lo 2>/dev/null | grep -o 'alpha [^ ]* beta [^ ]*')"; $t/tc/tc qdisc del dev lo root 2>/dev/null; done
 for o in sample-point dsample-point xsample-point; do for sp in 0.875 0 1 nan 1e30 -1 2; do out=$($t/ip/ip link set vcan0 type can bitrate 500000 $o $sp 2>&1); echo "can $o $sp: rc=$? reports=$(echo "$out" | e) $(echo "$out" | grep -v 'runtime error' | grep -v '^ *[0-9a-f ]*\^\|^ *[0-9]* |\|^ *$' | head -1)"; done; done; echo; done
