#!/bin/sh
# probe.sh IP : IP is an ip binary. Needs root and CONFIG_IPV6_ILA, CONFIG_NET_FOU.
# Each row starts from one ila mapping (2001:db8:1:2 -> 2001:db8:3:4) and one fou port (5555 ipproto 4), runs
# "ip WORDS", and reports "rc N: ila A fou B": the number of ila mappings and fou ports afterwards.
IP=$1 bad=0
reset() {
	$IP ila list 2>/dev/null | while read m l rest; do $IP ila del loc_match "$m" loc "$l" 2>/dev/null; done
	$IP ila del 2>/dev/null
	$IP fou show 2>/dev/null | sed -n 's/^port \([0-9]*\).*/\1/p' | while read p; do $IP fou del port "$p"; done
	$IP ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4
	$IP fou add port 5555 ipproto 4
}
row() { # description, expected, words
	d=$1 e=$2; shift 2
	reset
	$IP "$@" >/dev/null 2>&1; rc=$?
	got="rc $rc: ila $($IP ila list | grep -c .) fou $($IP fou show | grep -c '^port')"
	[ "$got" = "$e" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-50s expected [%s] got [%s]\n' "$v" "$d" "$e" "$got"
}
row "positive: ila add"                        "rc 0: ila 2 fou 1" ila add loc_match 2001:db8:1:9 loc 2001:db8:3:9
row "positive: ila add with csum-mode"         "rc 0: ila 2 fou 1" ila add loc_match 2001:db8:1:9 loc 2001:db8:3:9 csum-mode adj-transport
row "positive: ila del"                        "rc 0: ila 0 fou 1" ila del loc_match 2001:db8:1:2 loc 2001:db8:3:4
row "negative: ila add, no loc"                "rc 1: ila 1 fou 1" ila add loc_match 2001:db8:1:9
row "negative: ila add, no loc_match"          "rc 1: ila 1 fou 1" ila add loc 2001:db8:3:9
row "negative: ila add, bad csum-mode"         "rc 1: ila 1 fou 1" ila add loc_match 2001:db8:1:9 loc 2001:db8:3:9 csum-mode frob
row "negative: ila add, bad ident-type"        "rc 1: ila 1 fou 1" ila add loc_match 2001:db8:1:9 loc 2001:db8:3:9 ident-type frob
row "negative: ila add, bad locator"           "rc 1: ila 1 fou 1" ila add loc_match 2001:db8:1:9 loc frob
row "negative: ila add, no such dev"           "rc 1: ila 1 fou 1" ila add loc_match 2001:db8:1:9 loc 2001:db8:3:9 dev nosuch
row "corner: ila add, no words"                "rc 1: ila 1 fou 1" ila add
row "negative: ila del, bad csum-mode"         "rc 1: ila 1 fou 1" ila del loc_match 2001:db8:1:2 loc 2001:db8:3:4 csum-mode frob
row "positive: fou add"                        "rc 0: ila 1 fou 2" fou add port 5566 ipproto 47
row "positive: fou add gue"                    "rc 0: ila 1 fou 2" fou add port 5567 gue
row "positive: fou del"                        "rc 0: ila 1 fou 0" fou del port 5555
row "negative: fou add, no port"               "rc 1: ila 1 fou 1" fou add ipproto 4
row "negative: fou add, no ipproto or gue"     "rc 1: ila 1 fou 1" fou add port 5566
row "negative: fou add, ipproto and gue"       "rc 1: ila 1 fou 1" fou add port 5566 gue ipproto 4
row "negative: fou add, peer without peer_port" "rc 1: ila 1 fou 1" fou add port 5566 ipproto 4 peer 192.0.2.1
row "negative: fou del, no port"               "rc 1: ila 1 fou 1" fou del ipproto 4
row "corner: fou add, no words"                "rc 1: ila 1 fou 1" fou add
echo "$bad failed"
