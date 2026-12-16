#!/bin/sh
# flower repro: replay the tcflowerwrite corpus rows behind W370/W372/W383-W387.
# usage: flower-repro.sh <iproute2-tree-with-ASan-build>
set -u
TREE="${1:?usage: flower-repro.sh <tree>}"
TC="$TREE/tc/tc"
IP="$TREE/ip/ip"

# option strings, built to the corpus sizes
G4091="0102:80:$(python3 -c 'print("0"*4083)')"          # ng-072: 4091 chars
G4096="0102:80:$(python3 -c 'print("0"*4088)')"          # ng-074: 4096 chars
V4095="$(python3 -c 'print("0"*4095)')"                  # ec-161
V4096="$(python3 -c 'print("0"*4096)')"                  # ec-162
E5000="$(python3 -c 'print("1"*5000)'):1"               # ng-071: colon at 5000
export ASAN_OPTIONS=detect_leaks=0 TC IP G4091 G4096 V4095 V4096 E5000

unshare -Urmn sh -c '
run() {
    pref="$1"; proto="$2"; shift 2
    printf "\n=== pref %s (%s): %s ===\n" "$pref" "$proto" \
        "$(printf "%s " "$@" | cut -c1-160)"
    "$TC" filter add dev d0 ingress pref "$pref" protocol "$proto" \
        handle 1 flower "$@"
    rc=$?
    printf "rc=%s\n" "$rc"
    if [ "$rc" -eq 0 ]; then
        "$TC" filter show dev d0 ingress | grep -A3 "pref $pref "
    fi
}

$IP link add d0 address 02:00:00:00:02:00 type dummy
$IP link set d0 addrgenmode none
$IP link set d0 up
$TC qdisc add dev d0 clsact

# --- W370: short/dotted MAC, returned length ignored ---
run 11 ip  dst_mac aa                      # ec-066
run 12 ip  dst_mac 1.2.3.4                 # ec-067
run 13 arp arp_sha aa                      # ec-068
run 14 ip  dst 10.0.0.1                    # ec-069 (W325+W370)

# --- W372: /0 /49 /64 /65 prefix masks ---
run 21 ip  dst_mac 02:00:00:00:00:01/0     # ec-059
run 22 ip  dst_mac 02:00:00:00:00:01/49    # ec-057
run 23 ip  dst_mac 02:00:00:00:00:01/64    # ec-058
run 24 ip  dst_mac 02:00:00:00:00:01/65    # ec-060

# --- W383: geneve option buffer ---
run 31 ip  geneve_opts "$G4091"             # ng-072
run 32 ip  geneve_opts "$G4096"             # ng-074

# --- W384: vxlan option buffer ---
run 41 ip  vxlan_opts "$V4095"              # ec-161
run 42 ip  vxlan_opts "$V4096"              # ec-162

# --- W385/W386: erspan mask ---
run 51 ip  erspan_opts 1                    # ng-070
run 52 ip  erspan_opts "$E5000"             # ng-071

# --- W387: gtp token ---
run 61 ip  gtp_opts 1                       # ng-075
run 62 ip  gtp_opts 1:2/ff                  # ng-076
run 63 ip  gtp_opts 1:2:3                   # ec-165
' 2>&1
