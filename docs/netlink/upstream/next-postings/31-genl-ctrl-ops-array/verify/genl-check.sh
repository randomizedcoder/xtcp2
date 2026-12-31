#!/bin/sh
# genl-check.sh DIR: run each row with DIR/genl/genl. A row passes when the
# exit status is the expected one and no sanitizer report is printed.
# Row: description | expected status | arguments
set -u
bin=$1/genl/genl
out=$(mktemp -d)
pass=0; fail=0; n=0
while IFS='|' read -r desc expected args; do
	[ -n "$desc" ] || continue
	n=$((n + 1))
	IFS=" " read -r a1 a2 a3 a4 a5 <<ARGS
$args
ARGS
	ASAN_OPTIONS=detect_leaks=0 "$bin" ${a1:+"$a1"} ${a2:+"$a2"} ${a3:+"$a3"} ${a4:+"$a4"} ${a5:+"$a5"} > "$out/$n.out" 2> "$out/$n.err"
	rc=$?
	san=$(grep -m1 -E 'ERROR: AddressSanitizer|runtime error|stack smashing' "$out/$n.err")
	if [ "$rc" = "$expected" ] && [ -z "$san" ]; then
		pass=$((pass + 1)); echo "PASS: $desc"
	else
		fail=$((fail + 1)); echo "FAIL: $desc"; echo "      status $rc, expected $expected"
		[ -z "$san" ] || echo "      $san"
		grep -m1 -E 'WRITE of size|in print_ctrl_ops' "$out/$n.err" | sed 's/^ */      /; s/0x[0-9a-f]*/ADDR/g'
		grep -m1 -E '#[0-9]+ .* in print_ctrl_ops' "$out/$n.err" | sed 's/^ */      /; s/0x[0-9a-f]*/ADDR/g; s| /.*/genl/| genl/|'
	fi
	echo "      stdout: $(wc -l < "$out/$n.out") lines, cksum $(cksum < "$out/$n.out" | cut -d' ' -f1)"
done <<'ROWS'
positive: list every family|0|ctrl list
positive: get the nlctrl family by name|0|ctrl get name nlctrl
positive: get the nlctrl family by id|0|ctrl get id 16
positive: list every family, JSON|0|-j ctrl list
negative: get a family that does not exist|255|ctrl get name nosuchfamily
corner: get with no name or id|255|ctrl get
ROWS
echo "rows: $n pass: $pass fail: $fail"
