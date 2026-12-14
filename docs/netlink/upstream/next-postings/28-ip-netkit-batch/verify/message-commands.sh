#!/bin/sh
# message-commands.sh IP : the commands of the commit message, as written (run under unshare -rn)
PATH=$(dirname "$1"):$PATH
cd "$(mktemp -d)" || exit 1
printf 'link add nk0 type netkit mode l2 peer name nk0p\nlink add nk1 type netkit mode l2 peer name nk1p\n' > netkit.batch
echo '$ cat netkit.batch'; cat netkit.batch
echo '$ ip -batch netkit.batch'; ip -batch netkit.batch; echo "rc $?"
ip -o link show type netkit | cut -d: -f2 | tr '\n' ' '; echo
ip link del nk0; ip link del nk1 2>/dev/null
printf 'link add a0 type netkit peer name a1\nlink add b0 type netkit blackhole\n' > netkit.batch
echo '$ cat netkit.batch'; cat netkit.batch
echo '$ ip -batch netkit.batch'; ip -batch netkit.batch; echo "rc $?"
echo "\$ ip -d link show b0 | grep -o 'policy.*blackhole'"; ip -d link show b0 | grep -o 'policy.*blackhole'
