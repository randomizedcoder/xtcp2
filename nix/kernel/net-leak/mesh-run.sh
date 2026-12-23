# mesh-run.sh KIND DEBUG CASES: walk the case table against
# mesh_path_move_to_queue(). KIND is stock or fixed, DEBUG is 1 when the
# kernel carries the test knobs.
kind=$1 debug=$2 cases=$3
A=wlan0 G1=wlan1 G2=wlan2
K=/sys/kernel/debug/kmemleak
P=/sys/module/mac80211/parameters
F=/sys/kernel/debug/failslab
gates_now=0 pass=0 failed=0 skipped=0 rownum=0

die() { echo "NETLEAK_HARNESS_FAIL: $*"; exit 1; }
mac() { cat "/sys/class/net/$1/address"; }
phy() { cat "/sys/class/net/$1/phy80211/name"; }

mesh_up() {
  ip link set "$1" down
  iw dev "$1" set type mp || die "set type mp $1"
  ip link set "$1" up || die "up $1"
  iw dev "$1" mesh join bn1 freq 2412 || die "mesh join $1"
}

gate_on() {
  iw dev "$1" set mesh_param mesh_hwmp_root_interval=1000 || die "root interval"
  iw dev "$1" set mesh_param mesh_hwmp_active_path_to_root_timeout=2000 || die "root timeout"
  iw dev "$1" set mesh_param mesh_gate_announcements=1 || die "gate announcements"
  iw dev "$1" set mesh_param mesh_hwmp_rootmode=2 || die "rootmode"
}

wait_for() { # tries command...
  local tries=$1; shift
  while [ "$tries" -gt 0 ]; do "$@" && return 0; sleep 1; tries=$((tries - 1)); done
  return 1
}
has_path() { iw dev $A mpath dump | grep -qi "^$(mac "$1")"; }
peers_up() { [ "$(iw dev $A station dump | grep -c ESTAB)" -ge 2 ]; }

# gates: 0 none, 1 one active, 2 two active, 9 known but cut off.
set_gates() {
  [ "$1" = "$gates_now" ] && return 0
  case $1 in
    1) gate_on $G1; wait_for 20 has_path $G1 || die "no path to gate 1" ;;
    2) gate_on $G2; wait_for 20 has_path $G2 || die "no path to gate 2" ;;
    9)
      echo 2 > "/sys/kernel/debug/ieee80211/$(phy $G1)/hwsim/group"
      echo 4 > "/sys/kernel/debug/ieee80211/$(phy $G2)/hwsim/group"
      sleep 5
      rawsend $A "$(mac $G1)" 1; rawsend $A "$(mac $G2)" 1
      sleep 3
      ;;
  esac
  gates_now=$1
  echo "  | gates=$1"; iw dev $A mpath dump | sed 's/^/  | /'
}

knobs() { # prefill fail_move fail_copy
  [ "$debug" = 1 ] || return 0
  echo "$1" > $P/bn1_prefill_gate
  echo "$2" > $P/bn1_fail_move_at
  echo "$3" > $P/bn1_fail_copy_at
}

failslab_arm() {
  local range
  range=$(awk '$3 == "mesh_path_send_to_gates" { s = $1; while ((getline) > 0) if ($1 != s) { print s, $1; exit } }' /proc/kallsyms)
  [ -n "$range" ] || die "mesh_path_send_to_gates not in kallsyms"
  set -- $range
  echo "  | failslab range 0x$1-0x$2"
  echo N > $F/task-filter
  echo 32 > $F/stacktrace-depth
  echo "0x$1" > $F/require-start
  echo "0x$2" > $F/require-end
  echo 1 > $F/verbose
  echo 1 > $F/times
  echo 100 > $F/probability
}
failslab_off() { echo 0 > $F/probability; echo 0 > $F/require-start; echo 0 > $F/require-end; }

# Rounds 1-3 also send mesh frames from each CPU, so the timer path reruns
# on every CPU; the last rounds let those drain.
scrub() {
  local cpu j
  for cpu in 1 2 4 8; do
    taskset $cpu rawsend lo 00:00:00:00:00:00 20
    taskset $cpu ping -c 3 -i 0.02 -q 127.0.0.1 > /dev/null 2>&1 || true
    [ "$1" -le 3 ] || continue
    for j in 1 2 3 4; do
      taskset $cpu rawsend $A "$(printf '02:ef:%02x:%02x:%02x:%02x' $rownum $1 $cpu $j)" 1
    done
  done
  return 0
}

field() { tr ' ' '\n' <<<"$1" | grep "^$2=" || true; }

run_row() {
  local id=$1 knd=$2 layer=$3 desc=$4 gates=$5 n=$6 pre=$7 fm=$8 fc=$9 fs=${10} want
  [ "$kind" = fixed ] && want=${12} || want=${11}
  if [ "$layer" = 2 ] && [ "$debug" != 1 ]; then
    echo "SKIP $id $knd: $desc: needs the debug kernel"; skipped=$((skipped + 1)); return 0
  fi
  rownum=$((rownum + 1))
  set_gates "$gates"
  dmesg -c > /dev/null
  echo clear > $K
  knobs "$pre" "$fm" "$fc"
  [ "$fs" = 1 ] && failslab_arm
  local dst
  dst=$(printf '02:ee:00:00:00:%02x' $rownum)
  rawsend $A "$dst" "$n" &
  local rpid=$!
  wait $rpid || die "rawsend"
  sleep 3
  # Frames still waiting on the failed path (the QLEN column).
  local qlen
  qlen=$(iw dev $A mpath dump | awk -v d="$dst" 'tolower($1) == d { print $6 }')
  [ "$fs" = 1 ] && failslab_off
  knobs 0 0 0
  local log ret calls stranded warn total mine leak got
  log=$(dmesg -c)
  # A stale pointer on the interrupt stack can hide the list from kmemleak,
  # so run other softirq work on every CPU before each scan. Count by pid.
  local round
  for round in 1 2 3 4 5; do
    sleep 5; scrub $round; echo scan > $K; sleep 1; echo scan > $K
    total=$(grep -c 'unreferenced object' $K || true)
    mine=$(grep -c "comm \"rawsend\", pid $rpid," $K || true)
    [ "$mine" -gt 0 ] && break
  done
  [ "$round" -le 3 ] && sleep 4 # let the scrub's mesh frames time out
  warn=$(grep -c 'WARNING:.*mesh_path' <<<"$log" || true)
  [ "$warn" -gt 0 ] && warn=1
  [ "$mine" -gt 0 ] && leak=1 || leak=0
  if [ "$debug" = 1 ]; then
    ret=$(sed -n 's/.*bn1: send_to_gates ret=\(-\?[0-9]*\).*/\1/p' <<<"$log" | tail -1)
    calls=$(grep -c 'bn1: enter' <<<"$log" || true)
    stranded=$(sed -n 's/.*bn1: stranded=\([0-9]*\).*/\1/p' <<<"$log" | awk '{ s += $1 } END { print s + 0 }')
    got="ret=${ret:-none} calls=$calls stranded=$stranded warn=$warn leak=$leak qlen=${qlen:-none}"
  else
    want="$(field "$want" warn) $(field "$want" leak) $(field "$want" qlen)"
    got="warn=$warn leak=$leak qlen=${qlen:-none}"
  fi
  grep -E 'bn1:|WARNING:|FAULT_INJECTION|queue full' <<<"$log" | sed 's/^/  | /' || true
  if [ "$want" = "$got" ]; then
    echo "PASS $id $knd: $desc: expected [$want], got [$got] (kmemleak objects=$total, from rawsend=$mine)"
    pass=$((pass + 1))
  else
    echo "FAIL $id $knd: $desc: expected [$want], got [$got] (kmemleak objects=$total, from rawsend=$mine)"
    failed=$((failed + 1))
  fi
  [ "$mine" -gt 0 ] && grep -A 16 "pid $rpid," $K | head -n 36 | sed 's/^/  | /'
  echo clear > $K
}

ip link set lo up
for d in $A $G1 $G2; do mesh_up $d; done
iw dev $A set mesh_param mesh_hwmp_max_preq_retries=1 || die "preq retries"
wait_for 30 peers_up || die "mesh peers did not come up"
iw dev $A station dump | grep -E 'Station|plink' | sed 's/^/  | /'

while IFS=$'\t' read -r id knd layer desc gates n pre fm fc fs ws wf; do
  [ "$id" = id ] && continue
  run_row "$id" "$knd" "$layer" "$desc" "$gates" "$n" "$pre" "$fm" "$fc" "$fs" "$ws" "$wf"
done < "$cases"

# Teardown: leaving the mesh frees every path, and with it any frames a
# row left on a path's queue. Earlier reports were cleared row by row.
iw dev $A mpath dump | sed 's/^/  | /'
iw dev $A mesh leave || die "mesh leave"
for round in 1 2 3; do
  sleep 5; scrub 9; echo scan > $K; sleep 1; echo scan > $K
done
left=$(grep -c 'comm "rawsend"' $K || true)
if [ "$left" = 0 ]; then
  echo "PASS T01 teardown: mesh leave, then kmemleak: expected [leak=0], got [leak=0]"
  pass=$((pass + 1))
else
  echo "FAIL T01 teardown: mesh leave, then kmemleak: expected [leak=0], got [objects=$left]"
  failed=$((failed + 1))
  grep -B1 -A 16 'comm "rawsend"' $K | head -n 40 | sed 's/^/  | /'
fi

echo "NETLEAK_MESH_SUMMARY kind=$kind debug=$debug pass=$pass fail=$failed skip=$skipped"
[ "$failed" = 0 ]
