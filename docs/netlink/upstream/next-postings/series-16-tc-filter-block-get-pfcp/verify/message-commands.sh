#!/bin/sh
# message-commands.sh TREE : the commands of the two commit messages, as written. Run under unshare -rn.
PATH=$1/tc:$PATH
set -x
tc qdisc add dev lo ingress_block 20 clsact
tc filter add block 20 pref 1 handle 1 matchall action drop
tc filter get block 20 pref 1 handle 1 protocol all matchall
tc chain add block 20 chain 5
tc chain get block 20 chain 5
tc qdisc del dev lo clsact
tc qdisc add dev lo clsact
tc filter add dev lo ingress protocol ip flower \
      enc_dst_port 8805 pfcp_opts 1:123456789/ff:ffffffffff action drop
tc -j filter show dev lo ingress
tc filter show dev lo ingress
