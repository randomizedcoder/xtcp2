ip=$1/ip/ip; $ip link set lo up
b(){ printf '%b' "$2" > /tmp/b.$$; echo "--- $1"; printf '%b' "$2" | sed 's/^/  | /'; $ip $3 -batch /tmp/b.$$ 2>&1 | sed 's/^/  /'; echo "  rc ${PIPESTATUS[0]}"; $ip -d -o link show type netkit | sed 's/^/  > /' | cut -c1-200 | grep -o '> [0-9]*: [^:]*\|netkit.*scrub [a-z]*' | paste -sd' '; $ip link show type netkit | awk -F': ' '/^[0-9]/{print $2}' | sed 's/@.*//' | while read d; do $ip link del $d 2>/dev/null; done; }
b "two with mode and peer" 'link add na type netkit mode l2 peer name pa\nlink add nb type netkit mode l2 peer name pb\n'
b "two with peer only" 'link add na type netkit peer name pa\nlink add nb type netkit peer name pb\n'
b "peer then none" 'link add na type netkit peer name pa\nlink add nb type netkit\n'
b "peer then policy" 'link add na type netkit peer name pa\nlink add nb type netkit blackhole\n'
b "mode then mode, force" 'link add na type netkit mode l2\nlink add nb type netkit mode l3\nlink add nc type netkit\n' -force
b "two plain" 'link add na type netkit\nlink add nb type netkit\n'
b "peer then none, strace-free" 'link add na type netkit peer name pa\nlink add nb type netkit\nlink add nc type netkit\n' -force
