#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 LOG DURATION_SEC BROKER" >&2
  exit 2
fi
log=$1
duration=$2
broker=$3
case "$broker" in
  nats) read_field=js_acked ;;
  redpanda) read_field=msgs ;;
  *) echo "unknown broker: $broker" >&2; exit 2 ;;
esac

field() {
  local line=$1 name=$2
  printf '%s\n' "$line" | awk -v name="$name" '
    { for (i = 1; i <= NF; i++) if ($i ~ ("^" name "=[0-9]+$")) {
        split($i, pair, "="); print pair[2]; exit
      }
    }'
}
count() { grep -acE "$1" "$log" || true; }

first_line=$(grep -am1 'XTCP2_CLICKPIPE_ROWS' "$log" || true)
last_line=$(grep -a 'XTCP2_CLICKPIPE_ROWS' "$log" | tail -n 1 || true)
previous_line=$(grep -a 'XTCP2_CLICKPIPE_ROWS' "$log" | tail -n 2 | head -n 1 || true)
rows_last=$(field "$last_line" rows)
read_first=$(field "$first_line" "$read_field")
read_last=$(field "$last_line" "$read_field")
read_previous=$(field "$previous_line" "$read_field")
netns_last=$(field "$last_line" netns)
cid_last=$(field "$last_line" container_id)
exc_last=$(field "$last_line" ingest_exc)
if [ "$broker" = redpanda ]; then exc_last=$(field "$last_line" kafka_exc); fi
disk_peak=$(grep -aoE 'disk=[0-9]+' "$log" | cut -d= -f2 | sort -n | tail -n 1 || true)
stack_fatal=$(count 'FATAL: (docker (pull|not ready)|clickhouse initdb|redpanda topic config|nats stream setup)')
spawned=$(count 'stress-[0-9]+: started')
panics=$(count 'panic:|fatal error:')

echo "  clickhouse rows at end: ${rows_last:-?}"
echo "  messages ClickHouse read: $(( ${read_last:-0} - ${read_first:-0} ))"
echo "  distinct netns / container_id: ${netns_last:-?} / ${cid_last:-?}"
echo "  ingest exceptions: ${exc_last:-?}"
echo "  docker disk peak: ${disk_peak:-?}%"
echo "  panics: $panics"

rc=0
fail() { echo "FAIL: $1"; rc=1; }
[ "$stack_fatal" -eq 0 ] || fail "pipeline stack startup failed"
[ "$spawned" -ge 1 ] || fail "no stress containers spawned"
[ "${rows_last:-0}" -ge 1 ] || fail "no rows reached ClickHouse"
[ "${netns_last:-0}" -ge 2 ] || fail "records from fewer than two netns"
[ "${cid_last:-0}" -ge 1 ] || fail "no container_id enrichment"
[ -n "$exc_last" ] && [ "$exc_last" -eq 0 ] || fail "ingest exceptions or missing exception count"
[ "${disk_peak:-0}" -lt 95 ] || fail "docker disk reached ${disk_peak}%"
[ "$panics" -eq 0 ] || fail "$panics panic(s) in transcript"

# Two consecutive samples must show current progress; a run-wide delta can
# conceal a stall near the end of the soak.
if [ -z "$read_last" ] || [ -z "$read_previous" ]; then
  fail "fewer than two message-read samples"
elif [ "$read_last" -le "$read_previous" ]; then
  fail "ClickHouse stopped reading messages ($read_previous -> $read_last)"
fi
sample_time=$(printf '%s\n' "$last_line" | awk '{print $2}')
sample_epoch=$(date -u -d "$sample_time" +%s 2>/dev/null || true)
previous_time=$(printf '%s\n' "$previous_line" | awk '{print $2}')
previous_epoch=$(date -u -d "$previous_time" +%s 2>/dev/null || true)
if [ -z "$sample_epoch" ]; then
  fail "missing or invalid final sample timestamp"
else
  age=$(( $(date +%s) - sample_epoch ))
  if [ "$age" -lt 0 ] || [ "$age" -gt 45 ]; then
    fail "final message-read sample is ${age}s old"
  fi
fi
if [ -z "$sample_epoch" ] || [ -z "$previous_epoch" ]; then
  fail "missing or invalid preceding sample timestamp"
elif [ $((sample_epoch - previous_epoch)) -gt 90 ] || [ "$sample_epoch" -le "$previous_epoch" ]; then
  fail "message-read samples are too far apart"
fi

if [ "$broker" = nats ]; then
  js_sent=$(field "$last_line" js_sent)
  js_stored=$(field "$last_line" js_stored)
  if [ -z "$js_sent" ] || [ -z "$js_stored" ]; then
    fail "missing NATS sent/stored counters"
  else
    js_lost=$((js_sent - js_stored))
    echo "  NATS messages sent / stored / lost: $js_sent / $js_stored / $js_lost"
    [ "$js_lost" -le $((js_sent / 100)) ] || fail "JetStream lost more than 1% of sent messages"
  fi
  expiry=$(awk '
    /XTCP2_CLICKPIPE_ROWS/ {
      found = 0
      for (i = 1; i <= NF; i++) if ($i ~ /^js_expired=[0-9]+$/) {
        split($i, pair, "="); found = 1
        if (pair[2] > max) max = pair[2]
      }
      if (!found) missing = 1
    }
    END { if (missing || NR == 0) print "invalid"; else print max + 0 }
  ' "$log")
  if [ "$expiry" = invalid ]; then
    fail "missing NATS expiry sample"
  else
    echo "  peak expired before ClickHouse: $expiry"
    [ "$expiry" -eq 0 ] || fail "$expiry message(s) expired before ClickHouse read them"
  fi
  starts=$(count '^XTCP2_NATS_OUTAGE_START')
  passes=$(count '^XTCP2_NATS_OUTAGE_PASS')
  failures=$(count '^XTCP2_NATS_OUTAGE_FAIL')
  echo "  NATS outages started / passed / failed: $starts / $passes / $failures"
  [ "$failures" -eq 0 ] || fail "$failures NATS outage(s) failed"
  [ "$starts" -eq $((passes + failures)) ] || fail "an NATS outage has no unique outcome"
  if [ "$duration" -ge 1800 ]; then
    [ "$passes" -ge 1 ] || fail "no NATS outage recovered"
  fi
fi

if [ "$rc" -eq 0 ]; then
  echo "PASS: ClickHouse read new messages through the end of the stress run"
fi
exit "$rc"
