#!/bin/sh
# demo-next.sh TREE: the rows for the iproute2-next cleanup (a quoted string
# longer than the 512-byte buffer). Each row: description, expected, got.
# The expected column is what the patched tc does; the number is the length
# of the needle that tc filter show prints back.
TREE="${1:?usage: demo-next.sh <iproute2 tree>}"
[ -n "${IN_NS:-}" ] || exec env IN_NS=1 unshare -Urmn "$0" "$@"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip" ASAN_OPTIONS=detect_leaks=0 NEEDLE=len
. "$(dirname "$(readlink -f "$0")")/lib.sh"
q() { printf 'nbyte("%s" at 0)' "$1"; }
row "control: 511 bytes" "ok 511" "$(q "$(rep 511 A)")"
row "control: 512 bytes" "ok 512" "$(q "$(rep 512 A)")"
row "control: 511 bytes and an escape (512)" "ok 512" "$(q "$(rep 511 A)\\x41")"
row "control: 512 bytes and an escape (513)" "ok 513" "$(q "$(rep 512 A)\\x41")"
row "control: 500 bytes, an escape, 11 bytes (512)" "ok 512" "$(q "$(rep 500 A)\\x41$(rep 11 B)")"
row "513 bytes" "ok 513" "$(q "$(rep 513 A)")"
row "500 bytes, an escape, 12 bytes (513)" "ok 513" "$(q "$(rep 500 A)\\x41$(rep 12 B)")"
row "510 bytes, an escape, 40 bytes (551)" "ok 551" "$(q "$(rep 510 A)\\x41$(rep 40 B)")"
row "1025 bytes" "ok 1025" "$(q "$(rep 1025 A)")"
row "2000 bytes" "ok 2000" "$(q "$(rep 2000 A)")"
done_rows
