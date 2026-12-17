#!/bin/bash
# demo.sh: vxlan FDB entries added with a source VNI. Each row makes its own
# device, runs a few plain commands and compares one result with what is
# expected. Rows marked "control" are expected to pass on every kernel.
MAC=02:00:00:00:0b:01
pass=0; fail=0

mkdev() { # $1 = "" or "external"
	ip link add vx0 type vxlan ${1:-id 100} dstport 4789 nolearning
}
count() { bridge fdb show dev vx0 | grep -c "^$MAC "; }
rc() { "$@" >/dev/null 2>&1 && echo ok || echo refused; }

# description | device | setup | probe | expected
rows='
get finds an entry added with another src_vni||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300|rc bridge fdb get $MAC dev vx0 self|ok
del removes an entry added with another src_vni||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300|rc bridge fdb del $MAC dev vx0 self|ok
a second add of the same MAC is refused||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300|rc bridge fdb add $MAC dev vx0 self dst 192.0.2.2|refused
the MAC has one entry after the second add||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300; bridge fdb add $MAC dev vx0 self dst 192.0.2.2 2>/dev/null|count|1
replace changes the entry added with another src_vni||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300; bridge fdb replace $MAC dev vx0 self dst 192.0.2.2|count|1
control: get finds an entry added with the device VNI as src_vni||bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 100|rc bridge fdb get $MAC dev vx0 self|ok
control: get finds an entry added without src_vni||bridge fdb add $MAC dev vx0 self dst 192.0.2.1|rc bridge fdb get $MAC dev vx0 self|ok
control: external device keeps one entry per src_vni|external|bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300; bridge fdb add $MAC dev vx0 self dst 192.0.2.2 src_vni 400|count|2
control: external device finds the entry by its vni|external|bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300|rc bridge fdb get $MAC dev vx0 self vni 300|ok
control: external device does not find it by another vni|external|bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300|rc bridge fdb get $MAC dev vx0 self vni 400|refused
'

while IFS='|' read -r desc dev setup probe want; do
	[ -z "$desc" ] && continue
	mkdev "$dev"
	eval "$setup"
	got=$(eval "$probe")
	if [ "$got" = "$want" ]; then
		echo "PASS: $desc"; pass=$((pass + 1))
	else
		echo "FAIL: $desc (expected $want, got $got)"; fail=$((fail + 1))
	fi
	ip link del vx0
done <<EOT
$rows
EOT

echo "--- not a pass/fail row: which flush removes the entry"
for v in 300 100; do
	mkdev ""
	bridge fdb add $MAC dev vx0 self dst 192.0.2.1 src_vni 300
	bridge fdb flush dev vx0 self src_vni $v
	echo "flush src_vni $v leaves $(count) entry"
	ip link del vx0
done

echo "rows: $((pass + fail)) pass: $pass fail: $fail"
[ $fail -eq 0 ]
