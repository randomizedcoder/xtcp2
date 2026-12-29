#!/bin/sh
# demo.sh TREE: the rows for the main posting (each quoted string keeps its
# own bytes). Each row: description, expected, got. The expected column is
# what the patched tc does; the needles are read back with tc filter show.
TREE="${1:?usage: demo.sh <iproute2 tree>}"
[ -n "${IN_NS:-}" ] || exec env IN_NS=1 unshare -Urmn "$0" "$@"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip" ASAN_OPTIONS=detect_leaks=0
. "$(dirname "$(readlink -f "$0")")/lib.sh"
row "control: one quoted string" 'ok "abc"' 'nbyte("abc" at 0)'
row "control: two strings without quotes" 'ok "abc" "xy"' 'nbyte(abc at 0) or nbyte(xy at 0)'
row "control: a quoted string, then one without quotes" 'ok "abc" "xy"' 'nbyte("abc" at 0) or nbyte(xy at 0)'
row "control: a string without quotes, then a quoted one" 'ok "abc" "xy"' 'nbyte(abc at 0) or nbyte("xy" at 0)'
row "control: the same quoted string twice" 'ok "abc" "abc"' 'nbyte("abc" at 0) or nbyte("abc" at 0)'
row "two quoted strings, the second shorter" 'ok "abc" "xy"' 'nbyte("abc" at 0) or nbyte("xy" at 0)'
row "two quoted strings, the second longer" 'ok "ab" "wxyz"' 'nbyte("ab" at 0) or nbyte("wxyz" at 0)'
row "two quoted strings with and not" 'ok "abc" "xy"' 'nbyte("abc" at 0) and not nbyte("xy" at 0)'
row "two quoted strings, the second written with escapes" 'ok "abc" "AB"' 'nbyte("abc" at 0) or nbyte("\x41\x42" at 0)'
row "three quoted strings" 'ok "abcd" "xy" "q"' 'nbyte("abcd" at 0) or nbyte("xy" at 0) or nbyte("q" at 0)'
done_rows
