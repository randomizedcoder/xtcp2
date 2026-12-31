M=02:00:00:00:0b:01
x() { echo "# $*"; "$@" 2>&1 | sed 's/^/  /'; }
echo "=== example"
x ip link add vx0 type vxlan id 100 dstport 4789 nolearning
x bridge fdb add $M dev vx0 self dst 192.0.2.1 src_vni 300
x bridge fdb get $M dev vx0 self
x bridge fdb add $M dev vx0 self dst 192.0.2.2
echo "# bridge fdb show dev vx0 | grep $M"; bridge fdb show dev vx0 | grep $M | sed 's/^/  /'
x bridge fdb del $M dev vx0 self
echo "# bridge fdb show dev vx0 | grep $M"; bridge fdb show dev vx0 | grep $M | sed 's/^/  /'
ip link del vx0
echo "=== link down: all-zero MAC with another src_vni, dynamic and permanent"
Z=00:00:00:00:00:00
for st in dynamic permanent; do
  ip link add vx0 type vxlan id 100 dstport 4789 nolearning
  ip link set vx0 up
  bridge fdb add $Z dev vx0 self dst 192.0.2.9 src_vni 300 $st; echo "add $st rc=$?"
  echo "before down:"; bridge fdb show dev vx0 | grep "^$Z" | sed 's/^/  /'
  ip link set vx0 down
  echo "after down:"; bridge fdb show dev vx0 | grep "^$Z" | sed 's/^/  /'
  ip link del vx0
done
echo "=== control: unicast MAC dynamic with another src_vni across link down"
ip link add vx0 type vxlan id 100 dstport 4789 nolearning; ip link set vx0 up
bridge fdb add $M dev vx0 self dst 192.0.2.9 src_vni 300 dynamic
ip link set vx0 down; echo "after down: $(bridge fdb show dev vx0 | grep -c "^$M") entry"; ip link del vx0
