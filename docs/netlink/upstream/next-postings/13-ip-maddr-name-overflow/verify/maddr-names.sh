#!/bin/sh
# maddr-names.sh IP : table test of the device name in "ip maddr show".
# Run in a fresh network namespace as root (unshare -n, or unshare -rn).
# Row: kind | device name | arguments | field checked | description
# Expected for every row: the device name, whole and nothing after it.
# shellcheck disable=SC2086
IP=$1
fail=0; n=0
N1=a
N14=b2345678901234
N15=c23456789012345
for d in $N1 $N14 $N15; do
	if ! $IP link add name "$d" type dummy || ! $IP link set dev "$d" up; then
		echo "SKIP: no dummy device"; exit 127
	fi
done
row() {
	kind=$1; name=$2; args=$3; how=$4; desc=$5
	n=$((n + 1))
	case $how in
	text) got=$($IP maddr show $args 2>&1 | sed -n "s/^[0-9]*:[[:space:]]*\(${name}\)\$/\1/p" | head -1) ;;
	json) got=$($IP -j maddr show $args 2>&1 | tr '{' '\n' | sed -n "s/.*\"ifname\":\"\(${name}\)\".*/\1/p" | head -1) ;;
	inet) got=$($IP -4 maddr show $args 2>&1 | grep -c "inet  224.0.0.1"); name=1 ;;
	none) got=$($IP maddr show $args 2>&1 | grep -c .); name=0 ;;
	esac
	if [ "$got" = "$name" ]; then r=ok; else r=FAIL; fail=$((fail + 1)); fi
	echo "$r $kind: $desc: expected [$name] got [$got]"
}
row positive $N1  "dev $N1"  text "1-character name, dev filter, text"
row positive $N1  "dev $N1"  json "1-character name, dev filter, JSON"
row positive $N1  ""         text "1-character name, no filter, text"
row positive $N14 "dev $N14" text "14-character name, dev filter, text"
row positive $N14 "dev $N14" json "14-character name, dev filter, JSON"
row positive $N14 ""         json "14-character name, no filter, JSON"
row boundary $N15 "dev $N15" text "15-character name (IFNAMSIZ - 1), dev filter, text"
row boundary $N15 "dev $N15" json "15-character name, dev filter, JSON"
row boundary $N15 ""         text "15-character name, no filter, text"
row boundary $N15 ""         json "15-character name, no filter, JSON"
row boundary $N15 "dev $N15" inet "15-character name, its IPv4 group is listed under it"
row corner   $N15 "$N15"     text "15-character name given without the dev word"
row corner   $N14 "dev $N14" inet "14-character name, its IPv4 group is listed (one device only)"
row negative x    "dev nosuchdevice0" none "unknown device: empty list"
row negative x    "dev c2345678901234" none "15-character name less its last character: empty list"
echo "rows $n, failed $fail"
[ $fail = 0 ]
