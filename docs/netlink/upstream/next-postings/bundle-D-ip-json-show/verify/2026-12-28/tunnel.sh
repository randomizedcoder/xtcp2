#!/bin/bash
# tunnel.sh TREE: "ip tunnel show" of one tunnel, with and without -j.
# Each row gives the arguments, the kind of output expected on stdout
# (json, text or empty) and the exit status expected. Rows marked "control"
# are expected to pass on every build.
if [ -z "$IN_NS" ]; then
	IN_NS=1 exec unshare -Urmn "$0" "$@"
fi
ip=$1/ip/ip
pass=0; fail=0
$ip link set lo up
$ip link add gre1 type gre local 192.0.2.1 remote 192.0.2.2
$ip link add sit1 type sit local 192.0.2.1 remote 192.0.2.3
$ip link add ip6t1 type ip6tnl local 2001:db8::1 remote 2001:db8::2

# description | arguments | expected output and status
rows='
-j show of one gre tunnel is JSON|-j tunnel show gre1|json 0
-j show of one sit tunnel is JSON|-j tunnel show sit1|json 0
-j show of the gre fallback device is JSON|-j tunnel show gre0|json 0
-j -6 show of one ip6tnl tunnel is JSON|-j -6 tunnel show ip6t1|json 0
-j -6 show of the ip6tnl fallback device is JSON|-j -6 tunnel show ip6tnl0|json 0
-p -j show of one gre tunnel is JSON|-p -j tunnel show gre1|json 0
control: -j show of all tunnels is JSON|-j tunnel show|json 0
control: -j -6 show of all tunnels is JSON|-j -6 tunnel show|json 0
control: show of one gre tunnel is text|tunnel show gre1|text 0
control: -6 show of one ip6tnl tunnel is text|-6 tunnel show ip6t1|text 0
control: -j -6 show of a name that does not exist prints nothing|-j -6 tunnel show nosuch|empty 1
control: -j show of a gre name that does not exist prints nothing|-j tunnel show gre9|empty 1
'

while IFS='|' read -r desc args want; do
	[ -z "$desc" ] && continue
	read -ra a <<< "$args"
	out=$("$ip" "${a[@]}" 2>/dev/null); rc=$?
	if [ -z "$out" ]; then kind=empty
	elif printf '%s' "$out" | jq -e . >/dev/null 2>&1; then kind=json
	else kind=text; fi
	if [ "$kind $rc" = "$want" ]; then pass=$((pass+1)); v=PASS; else fail=$((fail+1)); v=FAIL; fi
	printf '%s  %-62s want=%-7s got=%s\n' "$v" "$desc" "$want" "$kind $rc"
done <<EOT
$rows
EOT
echo "text of one tunnel, for comparing builds:"
$ip tunnel show gre1; $ip tunnel show sit1; $ip -6 tunnel show ip6t1; echo
echo "rows: $((pass+fail))  pass: $pass  fail: $fail"
