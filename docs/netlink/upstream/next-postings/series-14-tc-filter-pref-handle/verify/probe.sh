tc=$1/tc/tc; ip=$1/ip/ip
r(){ echo "\$ tc $*"; $tc "$@" 2>&1 | head -4; echo "rc ${PIPESTATUS[0]}"; }
$ip link add d0 type dummy; $tc qdisc add dev d0 clsact
$tc filter add dev d0 ingress pref 4464 matchall action drop
r filter add dev d0 ingress pref 70000 matchall action drop
r filter del dev d0 ingress pref 70000
r filter get dev d0 ingress pref 70000 protocol all handle 1 matchall
r filter show dev d0 ingress pref 70000
r filter show dev d0 ingress pref 65536
r filter show dev d0 ingress pref 65535
r filter show dev d0 ingress pref 0
r filter show dev d0 ingress pref -1
for k in matchall basic cgroup; do for h in 1junk foo 4294967297 -1 0x10 4294967295 0 ''; do
 $tc filter del dev d0 ingress pref 5 2>/dev/null
 echo "\$ $k handle '$h'"; $tc filter add dev d0 ingress pref 5 ${h:+handle $h} $k action drop 2>&1|head -2; echo "rc $? $($tc filter show dev d0 ingress pref 5 | grep -o 'handle 0x[0-9a-f]*')"
done; done
