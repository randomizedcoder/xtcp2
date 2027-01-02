#!/usr/bin/env bash
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# description|expected|broker|read samples|expiry samples|outage markers|age
cases=(
  'healthy NATS|PASS:|nats|1,2,3|0,0,0|start-pass|0'
  'healthy Redpanda|PASS:|redpanda|1,2,3|0,0,0|none|0'
  'late NATS stall|FAIL: ClickHouse stopped reading|nats|1,2,2|0,0,0|start-pass|0'
  'late Redpanda stall|FAIL: ClickHouse stopped reading|redpanda|1,2,2|0,0,0|none|0'
  'stale monitor|FAIL: final message-read sample|nats|1,2,3|0,0,0|start-pass|120'
  'transient expiry|FAIL: 2 message(s) expired|nats|1,2,3|0,2,0|start-pass|0'
  'missing expiry|FAIL: missing NATS expiry sample|nats|1,2,3|0,0,missing|start-pass|0'
  'stop failure|FAIL: 1 NATS outage(s) failed|nats|1,2,3|0,0,0|start-fail|0'
  'start failure after earlier pass|FAIL: an NATS outage has no unique outcome|nats|1,2,3|0,0,0|start-pass-start|0'
  'unfinished outage|FAIL: an NATS outage has no unique outcome|nats|1,2,3|0,0,0|start|0'
)

for row in "${cases[@]}"; do
  IFS='|' read -r description expected broker reads expiries outage age <<<"$row"
  IFS=',' read -r -a read_values <<<"$reads"
  IFS=',' read -r -a expiry_values <<<"$expiries"
  log=$work/transcript
  : > "$log"
  for idx in 0 1 2; do
    read_value=${read_values[idx]}
    expiry_value=${expiry_values[idx]}
    offset=$((age + (2 - idx) * 30))
    stamp=$(date -u -d "$offset seconds ago" +%FT%TZ)
    if [ "$broker" = nats ]; then
      suffix="js_sent=100 js_stored=100 js_acked=$read_value"
      if [ "$expiry_value" != missing ]; then suffix="$suffix js_expired=$expiry_value"; fi
    else
      suffix="msgs=$read_value"
    fi
    echo "XTCP2_CLICKPIPE_ROWS $stamp rows=10 netns=2 container_id=1 ingest_exc=0 kafka_exc=0 disk=20 $suffix" >> "$log"
  done
  echo 'stress-1: started' >> "$log"
  case "$outage" in
    none) ;;
    start) echo 'XTCP2_NATS_OUTAGE_START' >> "$log" ;;
    start-pass)
      echo 'XTCP2_NATS_OUTAGE_START' >> "$log"
      echo 'XTCP2_NATS_OUTAGE_PASS' >> "$log" ;;
    start-fail)
      echo 'XTCP2_NATS_OUTAGE_START' >> "$log"
      echo 'XTCP2_NATS_OUTAGE_FAIL (docker stop failed)' >> "$log" ;;
    start-pass-start)
      echo 'XTCP2_NATS_OUTAGE_START' >> "$log"
      echo 'XTCP2_NATS_OUTAGE_PASS' >> "$log"
      echo 'XTCP2_NATS_OUTAGE_START' >> "$log" ;;
  esac
  rc=0
  xtcp2-clickpipe-verdict "$log" 3600 "$broker" > "$work/output" || rc=$?
  if ! grep -Fq "$expected" "$work/output"; then
    echo "$description: missing $expected" >&2
    cat "$work/output" >&2
    exit 1
  fi
  if [ "$expected" = 'PASS:' ] && [ "$rc" -ne 0 ]; then
    echo "$description: expected exit 0, got $rc" >&2
    exit 1
  fi
  if [ "$expected" != 'PASS:' ] && [ "$rc" -eq 0 ]; then
    echo "$description: expected nonzero exit" >&2
    exit 1
  fi
  echo "$description: $expected"
done
