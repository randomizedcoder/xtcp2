# the commands in the commit messages, as written
echo "--- patch 1"
ip link add d0 address 02:00:00:00:00:10 type dummy
ip link add link d0 ms0 type macsec address 02:00:00:00:00:09
echo "rc=$?"
ip -d link show ms0 | grep -o 'macsec sci [0-9a-f]*'
ip link del ms0; ip link del d0
echo "--- patch 2"
ip link add d0 type dummy
ip link add link d0 ms0 type macsec port 1 replay on window 2147483648
ip -d link show ms0 | grep -o 'replay on window [-0-9]*'
ip -j -d link show ms0 | grep -o '"window":[-0-9]*'
ip macsec show ms0 | grep -o 'window [-0-9]*'
ip link del ms0; ip link del d0
echo "--- patch 3"
ip link add d0 type dummy
ip link add link d0 ms0 type macsec port 1 replay on \
    window 4294967295
echo "rc=$?"
ip -d link show ms0 | grep -o 'replay on window [-0-9]*'
