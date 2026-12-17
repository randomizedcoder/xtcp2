#!/bin/bash
# demo.sh: L2TPv3 session IDs in tunnels with UDP encapsulation. Each row
# starts in a new namespace with UDP tunnels 1 and 2 and IP tunnel 9, runs
# its steps (add:TUNNEL:SESSION or del:TUNNEL:SESSION) and compares the
# result of each step, and the sessions and l2tpeth devices left, with what
# is expected. Rows marked "control" are expected to pass on every kernel.
pass=0; fail=0
N="ip -n demo"

# description | steps | expected
rows='
a second session with the same ID in one tunnel is refused|add:1:2 add:1:2|ok refused 1 sessions 1 devices
the same, when the ID is also used in another tunnel|add:1:2 add:2:2 add:1:2|ok ok refused 2 sessions 2 devices
the same, in the tunnel that used the ID second|add:1:2 add:2:2 add:2:2|ok ok refused 2 sessions 2 devices
one delete removes the session after a refused add|add:1:2 add:1:2 del:1:2 del:1:2|ok refused ok refused 0 sessions 0 devices
control: two IDs in one tunnel|add:1:2 add:1:3|ok ok 2 sessions 2 devices
control: one ID in two UDP tunnels|add:1:2 add:2:2|ok ok 2 sessions 2 devices
control: delete, then add the ID again|add:1:2 del:1:2 add:1:2|ok ok ok 1 sessions 1 devices
control: delete in one of two tunnels, then add it again|add:1:2 add:2:2 del:1:2 add:1:2|ok ok ok ok 2 sessions 2 devices
control: the ID of an IP tunnel is refused in a UDP tunnel|add:9:2 add:1:2|ok refused 1 sessions 1 devices
control: the ID of a UDP tunnel is refused in an IP tunnel|add:1:2 add:9:2|ok refused 1 sessions 1 devices
'

while IFS='|' read -r desc steps want; do
	[ -z "$desc" ] && continue
	ip netns add demo
	$N link set lo up
	for t in 1 2; do
		$N l2tp add tunnel tunnel_id $t peer_tunnel_id $t encap udp \
			local 127.0.0.1 remote 127.0.0.1 udp_sport 500$t udp_dport 600$t
	done
	$N l2tp add tunnel tunnel_id 9 peer_tunnel_id 9 encap ip local 127.0.0.1 remote 127.0.0.2
	got=""
	for s in $steps; do
		IFS=: read -r op t id <<< "$s"
		if [ $op = add ]; then
			$N l2tp add session tunnel_id $t session_id $id peer_session_id $id >/dev/null 2>&1
		else
			$N l2tp del session tunnel_id $t session_id $id >/dev/null 2>&1
		fi && got+="ok " || got+="refused "
	done
	got+="$($N l2tp show session | grep -c '^Session') sessions $($N -o link | grep -c l2tpeth) devices"
	if [ "$got" = "$want" ]; then
		echo "PASS: $desc"; pass=$((pass + 1))
	else
		echo "FAIL: $desc"; echo "      expected: $want"; echo "      got:      $got"; fail=$((fail + 1))
	fi
	ip netns del demo
done <<EOT
$rows
EOT

echo "rows: $((pass + fail)) pass: $pass fail: $fail"
[ $fail -eq 0 ]
