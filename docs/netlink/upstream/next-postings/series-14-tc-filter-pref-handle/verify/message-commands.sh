#!/bin/sh
# message-commands.sh TREE : the commands in the commit messages, as written. Run under unshare -rn.
PATH=$1/tc:$1/ip:$PATH
set -x
ip link add d0 type dummy
tc qdisc add dev d0 clsact
tc filter add dev d0 ingress pref 4464 matchall action drop
tc filter show dev d0 ingress pref 70000; echo "rc $?"
tc filter show dev d0 ingress pref 65536; echo "rc $?"
tc filter add dev d0 ingress pref 5 handle 1junk matchall action drop; echo "rc $?"
tc filter show dev d0 ingress pref 5
tc filter add dev d0 ingress pref 6 handle foo matchall action drop; echo "rc $?"
tc filter add dev d0 ingress pref 7 handle 4294967297 matchall action drop; echo "rc $?"
tc filter show dev d0 ingress
