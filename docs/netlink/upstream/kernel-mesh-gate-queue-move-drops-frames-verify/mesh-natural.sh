# mesh-natural.sh SECONDS DEBUG: try to reach the stranded-frame exit of
# mesh_path_move_to_queue() with traffic alone: no fault injection, no knobs.
# One active gate and 200 destinations whose discovery keeps failing, sent
# from four CPUs, so path timers move frames to the gate from several CPUs.
secs=$1 debug=$2
A=wlan0 G1=wlan1
K=/sys/kernel/debug/kmemleak
die() { echo "NETLEAK_HARNESS_FAIL: $*"; exit 1; }
mac() { cat "/sys/class/net/$1/address"; }
for d in $A $G1; do
  ip link set $d down
  iw dev $d set type mp || die "type $d"
  ip link set $d up
  iw dev $d mesh join bn1 freq 2412 || die "join $d"
done
iw dev $G1 set mesh_param mesh_gate_announcements=1 || die gate
iw dev $G1 set mesh_param mesh_hwmp_rootmode=2 || die rootmode
tries=30
until iw dev $A mpath dump | grep -qi "^$(mac $G1)"; do
  sleep 1; tries=$((tries - 1)); [ $tries -gt 0 ] || die "no path to the gate"
done
# The gate stays active (root announcements keep its path fresh). Discovery
# for the fake destinations fails after one retry, as in the case table.
iw dev $A set mesh_param mesh_hwmp_max_preq_retries=1 || die retries
sleep 8
dmesg -c > /dev/null
echo clear > $K
# Four senders, one per CPU, each cycling 50 failing destinations, 10 frames each.
taskset 1 rawsend $A 02:ee:01:00:00:00 10 50 2000 &
taskset 2 rawsend $A 02:ee:02:00:00:00 10 50 2300 &
taskset 4 rawsend $A 02:ee:03:00:00:00 10 50 1900 &
taskset 8 rawsend $A 02:ee:04:00:00:00 10 50 2100 &
full=0 events=0 frames=0 calls=0 t=0
while [ $t -lt "$secs" ]; do
  sleep 10; t=$((t + 10))
  log=$(dmesg -c)
  full=$((full + $(grep -c 'mpath queue full' <<<"$log" || true)))
  calls=$((calls + $(grep -c 'Forwarding to' <<<"$log" || true)))
  if [ "$debug" = 1 ]; then
    events=$((events + $(grep -c 'bn1: stranded=[1-9]' <<<"$log" || true)))
    frames=$((frames + $(sed -n 's/.*bn1: stranded=\([0-9]*\).*/\1/p' <<<"$log" | awk '{ s += $1 } END { print s + 0 }')))
  fi
  if [ $((t % 60)) = 0 ]; then
    echo scan > $K
    echo "NATURAL_PROGRESS t=$t moves=$calls queue_full=$full stranded_events=$events stranded_frames=$frames kmemleak=$(grep -c 'unreferenced object' $K || true)"
  fi
done
kill $(jobs -p); wait
sleep 8; echo scan > $K; sleep 2; echo scan > $K
echo "NATURAL_RESULT secs=$secs debug=$debug moves=$calls queue_full=$full stranded_events=$events stranded_frames=$frames kmemleak=$(grep -c 'unreferenced object' $K || true) from_rawsend=$(grep -c 'comm "rawsend"' $K || true)"
head -n 40 $K | sed 's/^/  | /'
