#!/bin/sh
# msg28.sh IP : the two batch files of the commit message of posting 28
IP=$1; d=$(mktemp -d); cd "$d" || exit 1
printf 'link add nk0 type netkit mode l2 peer name nk0p\nlink add nk1 type netkit mode l2 peer name nk1p\n' > netkit.batch
echo '$ cat netkit.batch'; cat netkit.batch
echo '$ ip -batch netkit.batch'; $IP -batch netkit.batch; echo "rc $?"
$IP -o link show type netkit | awk '{printf " %s ", $2} END{print ""}' | tr -d ':'
$IP link del nk0 2>/dev/null; $IP link del nk1 2>/dev/null
printf 'link add a0 type netkit peer name a1\nlink add b0 type netkit blackhole\n' > netkit.batch
echo '$ cat netkit.batch'; cat netkit.batch
echo '$ ip -batch netkit.batch'; $IP -batch netkit.batch; echo "rc $?"
echo "\$ ip -d link show b0 | grep -o 'policy.*blackhole'"; $IP -d link show b0 | grep -o 'policy.*blackhole'
