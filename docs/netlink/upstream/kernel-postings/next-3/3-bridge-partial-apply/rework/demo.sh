#!/bin/bash
# demo.sh: bridge port requests that carry a valid setting and one that is
# out of range. Each row makes a new bridge and port, sends one request and
# prints whether it was accepted and what hairpin is afterwards (it starts
# off). "bridge link" does not send a cost of 0, so that row is ip link only.
# Rows marked "control" are expected to pass on every kernel.
pass=0; fail=0

B='bridge link set dev p0'
I='ip link set dev p0 type bridge_slave'

# description | request | expected
rows='
bridge link: hairpin on with cost 65536 changes nothing|$B hairpin on cost 65536|refused hairpin off
bridge link: hairpin on with priority 64 changes nothing|$B hairpin on priority 64|refused hairpin off
ip link: hairpin on with cost 0 changes nothing|$I hairpin on cost 0|refused hairpin off
ip link: hairpin on with cost 65536 changes nothing|$I hairpin on cost 65536|refused hairpin off
ip link: hairpin on with priority 64 changes nothing|$I hairpin on priority 64|refused hairpin off
ip link: hairpin on with group_fwd_mask 2 changes nothing|$I hairpin on group_fwd_mask 2|refused hairpin off
control: bridge link: cost 65536 alone is refused|$B cost 65536|refused hairpin off
control: bridge link: priority 64 alone is refused|$B priority 64|refused hairpin off
control: ip link: group_fwd_mask 2 alone is refused|$I group_fwd_mask 2|refused hairpin off
control: bridge link: hairpin on with cost 1|$B hairpin on cost 1|ok hairpin on
control: bridge link: hairpin on with cost 65535|$B hairpin on cost 65535|ok hairpin on
control: bridge link: hairpin on with priority 0|$B hairpin on priority 0|ok hairpin on
control: bridge link: hairpin on with priority 63|$B hairpin on priority 63|ok hairpin on
control: ip link: hairpin on with cost 1|$I hairpin on cost 1|ok hairpin on
control: ip link: hairpin on with cost 65535|$I hairpin on cost 65535|ok hairpin on
control: ip link: hairpin on with priority 63|$I hairpin on priority 63|ok hairpin on
control: ip link: hairpin on with group_fwd_mask 0|$I hairpin on group_fwd_mask 0|ok hairpin on
control: ip link: hairpin on with group_fwd_mask 0xfffd|$I hairpin on group_fwd_mask 0xfffd|ok hairpin on
'

while IFS='|' read -r desc req want; do
	[ -z "$desc" ] && continue
	ip link add br0 type bridge
	ip link add p0 type dummy
	ip link set p0 master br0
	if eval "$req" >/dev/null 2>&1; then got=ok; else got=refused; fi
	got="$got $(bridge -d link show dev p0 | grep -o 'hairpin [a-z]*')"
	if [ "$got" = "$want" ]; then
		echo "PASS: $desc"; pass=$((pass + 1))
	else
		echo "FAIL: $desc"
		echo "      expected: $want"
		echo "      got:      $got"
		fail=$((fail + 1))
	fi
	ip link del br0; ip link del p0
done <<EOT
$rows
EOT

echo "--- not a pass/fail row: the error text of each refusal"
ip link add br0 type bridge; ip link add p0 type dummy; ip link set p0 master br0
for r in "$B cost 65536" "$B priority 64" "$I cost 0" "$I priority 64" "$I group_fwd_mask 2"; do
	echo "$r: $(eval "$r" 2>&1 | tr '\n' ' ')"
done
ip link del br0; ip link del p0

echo "rows: $((pass + fail)) pass: $pass fail: $fail"
[ $fail -eq 0 ]
