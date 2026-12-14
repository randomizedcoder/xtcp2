# the commands in the commit message of patch 1, as written
ip link set lo up
ip xfrm monitor nokeys &
sleep 1
ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 \
        enc 'cbc(aes)' 0x000102030405060708090a0b0c0d0e0f
echo "rc=$?"
sleep 1
kill $!
