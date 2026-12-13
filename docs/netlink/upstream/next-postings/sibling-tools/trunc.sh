#!/bin/sh
# trunc.sh IP : run every prefix of each command line in $2, report crashes
IP=$1; F=$2
ip() { :; }
$IP link add d0 type dummy 2>/dev/null; $IP link set d0 up; $IP link set lo up
$IP addr add 10.0.0.1/24 dev d0; $IP -6 addr add 2001:db8:f::1/64 dev d0
while read -r line; do
  [ -z "$line" ] && continue
  set -- $line
  n=$#; i=3
  while [ $i -le $n ]; do
    args=$(echo "$line" | cut -d' ' -f1-$i)
    out=$($IP $args 2>&1 </dev/null); rc=$?
    if { [ $rc -ge 129 ] && [ $rc -le 160 ]; } || echo "$out" | grep -q -E 'AddressSanitizer|runtime error|SEGV'; then
      echo "CRASH rc=$rc: ip $args"; echo "$out" | grep -E 'ERROR|runtime error|#[0-3] ' | head -5
    fi
    $IP route flush table all proto static >/dev/null 2>&1
    i=$((i+1))
  done
done < $F
