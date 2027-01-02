#!/usr/bin/env bash
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# description|expected|broker|read samples|expiry samples|outage markers|age|variation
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
  'journal NATS with CRLF|PASS:|nats|1,2,3|0,0,0|start-pass-start-pass|0|journal'
  'journal Redpanda with CRLF|PASS:|redpanda|1,2,3|0,0,0|none|0|journal'
  'journal outage failed|FAIL: 1 NATS outage(s) failed|nats|1,2,3|0,0,0|start-fail|0|journal'
  'misordered outcomes|FAIL: an NATS outage has no unique outcome|nats|1,2,3|0,0,0|pass-start|0'
  'overlapping outages|FAIL: an NATS outage has no unique outcome|nats|1,2,3|0,0,0|start-start-pass-pass|0'
  'duplicate outcome|FAIL: an NATS outage has no unique outcome|nats|1,2,3|0,0,0|start-pass-pass|0'
  'missing outage|FAIL: no NATS outage recovered|nats|1,2,3|0,0,0|none|0'
  'invalid timestamp|FAIL: missing or invalid sample timestamp|nats|1,2,3|0,0,0|start-pass|0|invalid'
  'duplicate timestamp|FAIL: message-read samples out of order|nats|1,2,3|0,0,0|start-pass|0|duplicate'
  'future timestamp|FAIL: final message-read sample|redpanda|1,2,3|0,0,0|none|0|future'
  '90s gap|PASS:|redpanda|1,2,3|0,0,0|none|0|gap90'
  '91s gap|FAIL: message-read samples out of order|redpanda|1,2,3|0,0,0|none|0|gap91'
  'zero at 30 minutes|FAIL: NATS sent/stored counters must be positive|nats|1,2,3|0,0,0|start-pass|0|zero'
  'warm-up only|WARN: NATS accounting unavailable|nats|1,2,3|0,0,0|none|0|short'
  'missing counters|FAIL: missing NATS sent/stored|nats|1,2,3|0,0,0|start-pass|0|missing'
  'zero stored|FAIL: NATS sent/stored counters must be positive|nats|1,2,3|0,0,0|start-pass|0|no-storage'
  'exactly one percent|PASS:|nats|1,2,3|0,0,0|start-pass|0|limit'
  'over one percent|FAIL: JetStream lost|nats|1,2,3|0,0,0|start-pass|0|loss'
  'transient NATS exception|FAIL: ingest exceptions|nats|1,2,3|0,0,0|start-pass|0|exception'
  'transient Kafka exception|FAIL: ingest exceptions|redpanda|1,2,3|0,0,0|none|0|exception'
  'one Kafka query failed|WARN: 1 Kafka exception check|redpanda|1,2,3|0,0,0|none|0|query'
  'all Kafka queries failed|FAIL: missing successful exception check|redpanda|1,2,3|0,0,0|none|0|all-queries'
  'NATS startup failure|FAIL: pipeline stack startup failed|nats|1,2,3|0,0,0|start-pass|0|setup'
  'registry failure on boot|FAIL: pipeline stack startup failed: [  372.469103]|nats|1,2,3|0,0,0|none|0|pull'
  'TTL failure|FAIL: pipeline stack startup failed|redpanda|1,2,3|0,0,0|none|0|ttl'
  'disk peak 85|WARN: docker disk peaked at 85%|redpanda|1,2,3|0,0,0|none|0|warn'
  'disk peak 95|FAIL: docker disk reached 95%|nats|1,2,3|0,0,0|start-pass|0|full'
  'publisher reset|peak refused publishes: 227|nats|1,2,3|0,0,0|start-pass|0|reset'
  'stream sampled ahead|100 / 102 / 0|nats|1,2,3|0,0,0|start-pass|0|ahead'
  'slow live monitor|PASS:|nats|1,2,3|0,0,0|start-pass|49|live'
  'resource summary|rss_kb trend: 100 -> 120|nats|1,2,3|0,0,0|start-pass|0|resources'
)

emit() {
  printf '%s%s%s\n' "$prefix" "$1" "$cr" >> "$log"
}

for row in "${cases[@]}"; do
  IFS='|' read -r description expected broker reads expiries outage age variation <<<"$row"
  IFS=',' read -r -a read_values <<<"$reads"
  IFS=',' read -r -a expiry_values <<<"$expiries"
  IFS='-' read -r -a markers <<<"$outage"
  log=$work/transcript
  : > "$log"
  duration=3600
  now=$(date +%s)
  prefix=""
  cr=""
  sent=100
  stored=100
  case "$variation" in
    journal) prefix='[  123.456789] xtcp2-monitor[567]: '; cr=$'\r' ;;
    short) duration=540; sent=0; stored=0 ;;
    zero) duration=1800; sent=0; stored=0 ;;
    no-storage) stored=0 ;;
    missing) sent="" ;;
    ahead) stored=102 ;;
    limit) stored=99 ;;
    loss) stored=98 ;;
    pull) emit '[  372.469103] xtcp2-clickpipe-up[941]: FATAL: docker pull clickhouse failed' ;;
    setup) emit 'FATAL: nats stream setup failed' ;;
    ttl) emit 'FATAL: clickhouse stress TTL failed' ;;
    resources)
      emit 'XTCP2_RES_SNAPSHOT {"rss_kb":100,"threads":5}'
      emit 'XTCP2_RES_SNAPSHOT {"rss_kb":120,"threads":6}' ;;
  esac
  emit 'stress-1: started'
  for marker in "${markers[@]}"; do
    if [ "$marker" != none ]; then emit "XTCP2_NATS_OUTAGE_${marker^^} (test)"; fi
  done
  for idx in 0 1 2; do
    if [ "$variation" = pull ]; then break; fi
    read_value=${read_values[idx]}
    expiry_value=${expiry_values[idx]}
    offset=$((age + (2 - idx) * 30))
    disk=20
    refused=0
    exc=0
    case "$variation:$idx" in
      duplicate:1) offset=0 ;;
      future:2) offset=-120 ;;
      gap*:0) offset=120 ;;
      gap*:1) offset=${variation#gap} ;;
      reset:1) refused=227 ;;
      exception:1) exc=2 ;;
      query:2|all-queries:*) exc=err ;;
      warn:1) disk=85 ;;
      full:1) disk=95 ;;
    esac
    stamp=$(date -u -d "@$((now - offset))" +%FT%TZ)
    if [ "$variation:$idx" = invalid:2 ]; then stamp=invalid; fi
    if [ "$broker" = nats ]; then
      suffix="ingest_exc=$exc js_sent=$sent js_stored=$stored js_acked=$read_value js_refused=$refused js_redelivered=2"
      if [ "$expiry_value" != missing ]; then suffix="$suffix js_expired=$expiry_value"; fi
    else
      suffix="kafka_exc=$exc msgs=$read_value"
    fi
    emit "XTCP2_CLICKPIPE_ROWS $stamp rows=10 netns=2 container_id=1 disk=$disk $suffix"
  done

  rc=0
  if [ "$variation" = live ]; then
    (sleep 2; emit "XTCP2_CLICKPIPE_ROWS $(date -u +%FT%TZ) rows=12 netns=2 container_id=1 disk=21 ${suffix/js_acked=3/js_acked=4}") &
    monitor=$!
    xtcp2-clickpipe-verdict "$log" "$duration" "$broker" --wait-for-sample > "$work/output" || rc=$?
    wait "$monitor"
  else
    xtcp2-clickpipe-verdict "$log" "$duration" "$broker" > "$work/output" || rc=$?
  fi
  expected_rc=0
  if [[ "$expected" == FAIL:* ]]; then expected_rc=1; fi
  if [ "$rc" -ne "$expected_rc" ] || ! grep -Fq "$expected" "$work/output"; then
    echo "$description: expected $expected (exit $expected_rc), got exit $rc" >&2
    cat "$work/output" >&2
    exit 1
  fi
  echo "$description: $expected"
done
