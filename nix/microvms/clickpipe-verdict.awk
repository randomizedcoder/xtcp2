# Read the two consoles' combined transcript once, keeping only the current
# sample, the previous progress reading and run-wide counters.
BEGIN {
    now = systime()
    nats = broker == "nats"
    read_field = nats ? "js_acked" : "msgs"
    exc_field = nats ? "ingest_exc" : "kafka_exc"
}

function fail(reason) {
    print "FAIL: " reason
    failed = 1
}

function timestamp(stamp,    parts, epoch) {
    parts = stamp
    gsub(/[-T:Z]/, " ", parts)
    epoch = mktime(parts, 1)
    # mktime normalizes out-of-range dates. Require an exact UTC round trip.
    return strftime("%Y-%m-%dT%H:%M:%SZ", epoch, 1) == stamp ? epoch : -1
}

function numeric(value) {
    return value ~ /^[0-9]+$/
}

/FATAL: (docker (pull|not ready)|clickhouse (initdb|stress TTL)|redpanda topic config|nats stream setup)/ { startup_failure = $0 }
/stress-[0-9]+: started/ { spawned++ }
/panic:|fatal error:/ { panics++ }

/XTCP2_RES_SNAPSHOT/ {
    if (match($0, /"rss_kb":[ ]*([0-9]+)/, rss) && match($0, /"threads":[ ]*([0-9]+)/, threads)) {
        if (!snapshots++) {
            rss_first = rss[1]
            threads_first = threads[1]
        }
        rss_last = rss[1]
        threads_last = threads[1]
    }
}

# journal+console can prepend "[TIME] identifier[PID]: " and use CRLF.
# Locate the sentinel instead of depending on the number of prefix fields.
/XTCP2_CLICKPIPE_ROWS|XTCP2_NATS_OUTAGE_/ {
    sub(/\r+$/, "")
    sub(/^.*[[:space:]]XTCP2_/, "XTCP2_")
}

$1 == "XTCP2_NATS_OUTAGE_START" {
    if (pending) bad_order = 1
    pending = 1
    starts++
}
$1 == "XTCP2_NATS_OUTAGE_PASS" || $1 == "XTCP2_NATS_OUTAGE_FAIL" {
    if (!pending) bad_order = 1
    pending = 0
    if ($1 == "XTCP2_NATS_OUTAGE_PASS") passes++
    else failures++
}

$1 == "XTCP2_CLICKPIPE_ROWS" {
    previous_time = sample_time
    previous_read = sample[read_field]
    sample_time = timestamp($2)
    delete sample
    for (i = 3; i <= NF; i++) {
        if (split($i, pair, "=") == 2) sample[pair[1]] = pair[2]
    }
    if (!samples++) first_read = sample[read_field]
    if (numeric(sample["disk"]) && sample["disk"] + 0 > disk_peak) disk_peak = sample["disk"] + 0

    exc = sample[exc_field]
    if (numeric(exc)) {
        checks++
        if (exc + 0 > peak) peak = exc + 0
    } else if (!nats && exc == "err") query_errors++
    else missing_exc = 1

    if (nats) {
        # The publisher counter can reset when xtcp2 restarts. Keep the peak.
        if (numeric(sample["js_refused"]) && sample["js_refused"] + 0 > refused)
            refused = sample["js_refused"] + 0
        if (!numeric(sample["js_expired"])) missing_expiry = 1
        else if (sample["js_expired"] + 0 > expiry) expiry = sample["js_expired"] + 0
    }
}

function check_nats(    sent, stored, lost) {
    sent = sample["js_sent"]
    stored = sample["js_stored"]
    if (!numeric(sent) || !numeric(stored)) fail("missing NATS sent/stored counters")
    else if (sent == 0 && stored == 0 && duration < 1800)
        print "WARN: NATS accounting unavailable during warm-up"
    else if (sent <= 0 || stored <= 0) fail("NATS sent/stored counters must be positive")
    else {
        # Counters are sampled separately. A faster stream sample can lead.
        lost = sent > stored ? sent - stored : 0
        printf "  NATS messages sent / stored / lost: %d / %d / %d\n", sent, stored, lost
        if (lost * 100 > sent) fail("JetStream lost more than 1% of sent messages")
    }
    print "  peak refused publishes:", refused + 0
    print "  redelivered (last sample):", sample["js_redelivered"]
    print "  peak expired before ClickHouse:", expiry + 0
    if (missing_expiry) fail("missing NATS expiry sample")
    if (expiry) fail(expiry " message(s) expired before ClickHouse read them")

    printf "  NATS outages started / passed / failed: %d / %d / %d\n", starts, passes, failures
    if (failures) fail(failures " NATS outage(s) failed")
    if (pending || bad_order) fail("an NATS outage has no unique outcome")
    if (duration >= 1800 && !passes) fail("no NATS outage recovered")
}

END {
    # A failed image pull leaves every monitor empty. Report the cause once.
    if (startup_failure) {
        fail("pipeline stack startup failed: " startup_failure)
        exit 1
    }
    print "  clickhouse rows at end:", sample["rows"]
    print "  messages ClickHouse read:", sample[read_field] - first_read
    print "  distinct netns / container_id:", sample["netns"], "/", sample["container_id"]
    print "  peak ingest exceptions:", peak + 0
    printf "  docker disk peak: %d%%\n", disk_peak
    print "  panics:", panics + 0
    if (snapshots) {
        print "  rss_kb trend:", rss_first, "->", rss_last
        print "  threads trend:", threads_first, "->", threads_last
    }
    if (!spawned) fail("no stress containers spawned")
    if (!numeric(sample["rows"]) || sample["rows"] < 1) fail("no rows reached ClickHouse")
    if (!numeric(sample["netns"]) || sample["netns"] < 2) fail("records from fewer than two netns")
    if (!numeric(sample["container_id"]) || sample["container_id"] < 1) fail("no container_id enrichment")
    if (peak) fail("ingest exceptions during run")
    if (missing_exc || !checks) fail("missing successful exception check")
    if (checks && query_errors) print "WARN:", query_errors, "Kafka exception check(s) failed to run"
    if (disk_peak >= 95) fail("docker disk reached " disk_peak "%")
    else if (disk_peak >= 85) print "WARN: docker disk peaked at " disk_peak "%"
    if (panics) fail(panics " panic(s) in transcript")

    # TTL can shrink the row count even when the consumer is making progress.
    if (samples < 2 || !numeric(sample[read_field]) || !numeric(previous_read))
        fail("fewer than two message-read samples")
    else if (sample[read_field] + 0 <= previous_read + 0) fail("ClickHouse stopped reading messages")
    if (sample_time <= 0 || previous_time <= 0) fail("missing or invalid sample timestamp")
    else {
        age = now - sample_time
        if (age < 0 || age > 45) fail("final message-read sample is " age "s old")
        if (sample_time <= previous_time || sample_time - previous_time > 90)
            fail("message-read samples out of order or too far apart")
    }
    if (nats) check_nats()
    if (!failed) print "PASS: ClickHouse read new messages through the end of the stress run"
    exit failed ? 1 : 0
}
