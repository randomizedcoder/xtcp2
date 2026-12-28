#!/bin/sh
# run.sh TREE TESTDIR MSGSCRIPT : the commands of the commit message, then the testsuite file,
# each in its own network namespace. Needs dash in PATH.
IP=$1/ip/ip; T=$2; M=$3
export ASAN_OPTIONS=detect_leaks=0
echo "## commit message commands"
unshare -rn sh "$M" "$IP"
cd "$T" || exit 1
t=tests/ip/link/add_type_netkit_batch.t
echo "## testsuite file $t"
e=$(mktemp); o=$(mktemp); f=$(mktemp)
IP=$IP STD_ERR=$e STD_OUT=$o ERRF=$f unshare -rn dash "$t"
echo "test rc=$?"
echo "rows failed: $(grep -c 'expected \[' "$f")"
echo "## errf"; cat "$f"
echo "## stderr"; cat "$e"
rm -f "$e" "$o" "$f"
