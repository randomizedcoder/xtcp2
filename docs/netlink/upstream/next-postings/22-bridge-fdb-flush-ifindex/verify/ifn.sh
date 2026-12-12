ip=$1/ip/ip
$ip link add d5 index 5 type dummy
for n in if5 if05 if5x "if 5" if+5 if5.9 if4294967301 if-4294967291 if18446744073709551621 if99999999999999999999 if2147483648 if4294967295 if-1 if0 if ifx if6; do
  $ip link set dev d5 down
  $ip link set dev "$n" up 2>/dev/null; rc=$?
  st=$($ip -o link show dev d5 | grep -q "[<,]UP[,>]" && echo d5-up || echo d5-down)
  printf '%-26s rc %-3s %s\n' "[$n]" $rc $st
done
