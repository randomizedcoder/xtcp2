#!/bin/sh
# message-commands.sh TREE : the commands in the commit message, as written.
# Run as: unshare -rn sh message-commands.sh TREE
PATH=$1/ip:$PATH
set -x
ip link afstats dev nosuch; echo $?
ip link show dev nosuch; echo $?
