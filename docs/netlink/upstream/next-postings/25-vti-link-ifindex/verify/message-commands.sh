# the commands in the commit message, as written
ip link add d0 index 257 type dummy
ip link add v0 type vti local 192.0.2.1 remote 192.0.2.2 key 5 dev d0
ip link change v0 type vti ikey 6
echo "rc=$?"
ip -d link show v0 | sed -n '1p;3s/ addrgenmode.*//p'
