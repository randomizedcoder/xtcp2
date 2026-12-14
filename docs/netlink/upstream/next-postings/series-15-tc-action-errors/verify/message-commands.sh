#!/bin/sh
# message-commands.sh TREE : the commands in the commit messages, as written.
# Run under "unshare -rn" or as root in a spare namespace.
PATH=$1/tc:$PATH
set -x
tc actions get action gact index 99
echo $?
tc actions add action police rate 1mbit burst 10k avrate 1mbit
echo $?
