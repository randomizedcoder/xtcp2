# the commands in the commit messages, as written
echo "--- patch 1"
ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x131 \
    output-mark 0 mask 0xff \
    enc 'cbc(aes)' 0x000102030405060708090a0b0c0d0e0f
echo "rc=$?"
ip xfrm state list
echo "--- patch 2"
ip xfrm policy add src 192.0.2.0/24 dst 198.51.100.0/24 \
    proto gre key 0x10005 dir out
ip xfrm policy add src 192.0.2.0/24 dst 198.51.100.0/24 \
    proto gre key 0x20005 dir out
ip xfrm policy deleteall proto gre key 0x10005
echo "rc=$?"
ip xfrm policy list
