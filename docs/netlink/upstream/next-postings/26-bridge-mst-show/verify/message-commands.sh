# the commands in the commit message, as written
ip link add br0 type bridge
ip link add d0 type dummy
ip link set d0 master br0
bridge mst show
echo $?
