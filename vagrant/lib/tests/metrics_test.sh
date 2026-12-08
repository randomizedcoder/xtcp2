#!/usr/bin/env bash
# vagrant/lib/tests/metrics_test.sh — vagrant/lib/metrics.sh with a stubbed
# transport. Each row: description, then expected as "stdout|rc".
set -uo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "$dir/tap.sh"
# shellcheck source=/dev/null
source "$dir/../metrics.sh"

EDGE="$dir/testdata/edge.prom"
HELP_ONLY="$dir/testdata/help-only.prom"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# --- the stubbed transport ---------------------------------------------------
# A stub prints STUB_OUT, returns STUB_RC and records "<exec> <vm> <cmd>" in
# $work/cmd (a file: the stub runs inside a command substitution).
STUB_OUT=""
STUB_RC=0
vm_exec() {
  printf '%s\n' "vm_exec $*" >"$work/cmd"
  printf '%s' "$STUB_OUT"
  return "$STUB_RC"
}
vm_exec_root() {
  printf '%s\n' "vm_exec_root $*" >"$work/cmd"
  printf '%s' "$STUB_OUT"
  return "$STUB_RC"
}

# stub <out> <rc>
stub() {
  STUB_OUT="$1"
  STUB_RC="$2"
  : >"$work/cmd"
}

# res <cmd…>: "stdout|rc" of one call.
res() {
  local out rc
  out="$("$@")"
  rc=$?
  printf '%s|%s' "$out" "$rc"
}

# prom <file> <name> [label]
prom() {
  local f="$1"
  shift
  res prom_value "$@" <"$f"
}

prom_str() { # prom_str <text> <name> [label]
  local s="$1"
  shift
  res prom_value "$@" <<<"$s"
}

# --- prom_value --------------------------------------------------------------
# positive
t_check "prom_value: a plain gauge" "3|0" "$(prom "$EDGE" up_links)"
t_check "prom_value: a labelled series" "7|0" "$(prom "$EDGE" polls_total 'dev="a"')"
t_check "prom_value: the second label set" "11|0" "$(prom "$EDGE" polls_total 'dev="b"')"
t_check "prom_value: a negative value keeps its sign (H2)" "-99997|0" "$(prom "$EDGE" go_link_monitor_up_links_delta)"
t_check "prom_value: no label given takes the first labelled sample" "7|0" "$(prom "$EDGE" polls_total)"
# negative
t_check "prom_value: absent series" "|1" "$(prom "$EDGE" nosuch_metric)"
t_check "prom_value: HELP/TYPE only" "|1" "$(prom "$HELP_ONLY" up_links)"
t_check "prom_value: empty input" "|1" "$(prom_str "" up_links)"
t_check "prom_value: a label on an unlabelled series" "|1" "$(prom "$EDGE" up_links 'dev="a"')"
# boundary
t_check "prom_value: an exponent verbatim" "1.2e+06|0" "$(prom "$EDGE" rss_bytes)"
t_check "prom_value: NaN verbatim" "NaN|0" "$(prom "$EDGE" ratio_nan)"
t_check "prom_value: +Inf verbatim" "+Inf|0" "$(prom "$EDGE" ratio_inf)"
t_check "prom_value: a name with no value" "|1" "$(prom_str "up_links " up_links)"
# corner
t_check "prom_value: a prefix never matches a longer name (H1)" "1|0" "$(prom "$EDGE" polls)"
t_check "prom_value: the longer name itself" "9|0" "$(prom "$EDGE" polls_errors_total)"
t_check "prom_value: the value, not the timestamp (H3)" "5|0" "$(prom "$EDGE" stamped)"
t_check "prom_value: the label does not match" "|1" "$(prom "$EDGE" polls_total 'dev="c"')"
t_check "prom_value: an unterminated label set" "|1" "$(prom_str 'm{a="1" 4' m)"
t_check "prom_value: a tab separator" "4|0" "$(prom_str $'m\t4' m)"

# --- multiple labels and prom_sum -------------------------------------------
# positive
t_check "prom_value: two label substrings" "0.25|0" "$(prom "$EDGE" xtcp_histograms 'variable="complete"' 'quantile="0.99"')"
t_check "prom_sum: every reason of a fan-out" "42|0" "$(res prom_sum xtcp_tcp_dropped_total <"$EDGE")"
t_check "prom_sum: a label narrows the sum" "40|0" "$(res prom_sum xtcp_tcp_dropped_total 'reason="queue_depth"' <"$EDGE")"
# negative
t_check "prom_value: one label of two missing" "|1" "$(prom "$EDGE" xtcp_histograms 'variable="complete"' 'quantile="0.9"')"
t_check "prom_sum: an absent family is not 0" "|1" "$(res prom_sum nosuch_total <"$EDGE")"
t_check "prom_sum: HELP/TYPE only" "|1" "$(res prom_sum up_links <"$HELP_ONLY")"
# boundary
t_check "prom_sum: one sample" "3|0" "$(res prom_sum up_links <"$EDGE")"
t_check "prom_sum: a negative sample" "-99997|0" "$(res prom_sum go_link_monitor_up_links_delta <"$EDGE")"
# corner
t_check "prom_sum: a longer name is not summed in (tcp_dropped_bytes)" "2|0" "$(res prom_sum xtcp_tcp_dropped_total 'reason="attempts"' <"$EDGE")"
t_check "prom_value: the first reason only (why tcp_dropped needs prom_sum)" "2|0" "$(prom "$EDGE" xtcp_tcp_dropped_total)"
t_check "prom_value: label order does not matter" "0.25|0" "$(prom "$EDGE" xtcp_histograms 'quantile="0.99"' 'variable="complete"')"

# --- metrics_fetch / metric_get / metric_or_zero -----------------------------
body="$(cat "$EDGE")"
ok200="$body"$'\n'"200"

# positive
stub "$ok200" 0
t_check "metric_get: 200 with the series" "3|0" "$(res metric_get up_links)"
stub "$ok200" 0
t_check "metric_get: a labelled read" "11|0" "$(res metric_get polls_total 'dev="b"')"
stub "$ok200" 0
t_check "metrics_fetch: the body without the code line" "$body|0" "$(res metrics_fetch)"

stub "$ok200" 0
RT_METRICS_EXEC=vm_exec_root RT_METRICS_PORT=9317 RT_METRICS_TOKEN=tok metric_get up_links >/dev/null
t_check "metric_get: the command shape (exec, vm, -m, port, token, -w)" \
  "vm_exec_root victim curl -s -m 6 -H 'Authorization: Bearer tok' -w '\\n%{http_code}' 'http://127.0.0.1:9317/metrics'" \
  "$(cat "$work/cmd")"
stub "$ok200" 0
metric_get up_links >/dev/null
t_check "metric_get: the default shape (vm_exec, 9088, no token)" \
  "vm_exec victim curl -s -m 6 -w '\\n%{http_code}' 'http://127.0.0.1:9088/metrics'" \
  "$(cat "$work/cmd")"
stub "$ok200" 0
RT_METRICS_VM=attacker RT_METRICS_TIMEOUT=15 metric_get up_links >/dev/null
t_check "metric_get: the vm and timeout overrides" \
  "vm_exec attacker curl -s -m 15 -w '\\n%{http_code}' 'http://127.0.0.1:9088/metrics'" \
  "$(cat "$work/cmd")"

stub "$ok200" 0
( metrics_target vm_exec_root 9317 "" 15; metric_get up_links >/dev/null )
t_check "metrics_target: sets exec, port, no token and timeout" \
  "vm_exec_root victim curl -s -m 15 -w '\\n%{http_code}' 'http://127.0.0.1:9317/metrics'" \
  "$(cat "$work/cmd")"
stub "$ok200" 0
( export TOKEN_A=old; metrics_target vm_exec 9088 TOKEN_A; TOKEN_A=tok; metric_get up_links >/dev/null )
t_check "metrics_target: the token variable is read at call time, default timeout" \
  "vm_exec victim curl -s -m 6 -H 'Authorization: Bearer tok' -w '\\n%{http_code}' 'http://127.0.0.1:9088/metrics'" \
  "$(cat "$work/cmd")"

stub "$ok200" 0
( export TOKEN_B=""; metrics_target vm_exec 9088 TOKEN_B; metric_get up_links >/dev/null )
t_check "metrics_target: an empty token variable sends no header" \
  "vm_exec victim curl -s -m 6 -w '\\n%{http_code}' 'http://127.0.0.1:9088/metrics'" \
  "$(cat "$work/cmd")"

# negative
stub "$ok200" 0
t_check "metric_get: 200 without the series (the rt-11-13 P2)" "|1" "$(res metric_get go_link_monitor_up_links_total)"
stub "denied"$'\n'"401" 0
t_check "metric_get: 401" "|2" "$(res metric_get up_links)"
stub $'\n'"000" 28
t_check "metric_get: a curl timeout" "|2" "$(res metric_get up_links)"
stub "" 255
t_check "metric_get: a dead ssh" "|2" "$(res metric_get up_links)"
stub "up_links 3" 0
t_check "metric_get: output with no code line" "|2" "$(res metric_get up_links)"
# A 200 whose transfer died mid-body (curl -m fired after the headers):
# curl still prints %{http_code}=200 but exits 28. The cut-off tail must
# not read as absent series (PR #412 review).
trunc="up_links 3"$'\n'"200"
stub "$trunc" 28
t_check "metrics_fetch: a 200 with curl rc 28 (truncated body) fails" "|2" "$(res metrics_fetch)"
stub "$trunc" 28
t_check "metric_get: a truncated 200 is a failed scrape, even for a series in the partial body" "|2" "$(res metric_get up_links)"
stub "$trunc" 28
t_check "metric_count: a series cut off a truncated 200 is not 0" "|2" "$(res metric_count xtcp_tcp_dropped_total)"
stub "$trunc" 28
t_check "metric_sum_count: a fan-out cut off a truncated 200 is not 0" "|2" "$(res metric_sum_count xtcp_tcp_dropped_total)"
stub "$trunc" 18
t_check "metric_or_zero: a truncated 200 (curl rc 18, partial file) is the named default" "0|0" "$(res metric_or_zero up_links)"
# boundary
stub $'\n'"200" 0
t_check "metric_get: an empty 200" "|1" "$(res metric_get up_links)"
stub "$body"$'\n'"2000" 0
t_check "metric_get: a code that only starts with 200" "|2" "$(res metric_get up_links)"
# corner
stub "$ok200" 0
t_check "metric_or_zero: present" "3|0" "$(res metric_or_zero up_links)"
stub "$ok200" 0
t_check "metric_or_zero: series missing" "0|0" "$(res metric_or_zero nosuch_metric)"
stub $'\n'"000" 28
t_check "metric_or_zero: scrape failed" "0|0" "$(res metric_or_zero up_links)"
for s in "denied"$'\n'"401" $'\n'"000" "" $'\n'"200"; do
  stub "$s" 0
  t_check "metric_get: never prints a default ($(printf '%q' "$s"))" "" "$(metric_get up_links)"
done

stub "$ok200" 0
t_check "metric_sum: a fan-out over a scrape" "42|0" "$(res metric_sum xtcp_tcp_dropped_total)"
stub "$ok200" 0
t_check "metric_sum: absent" "|1" "$(res metric_sum nosuch_total)"
stub $'\n'"000" 28
t_check "metric_sum: scrape failed" "|2" "$(res metric_sum xtcp_tcp_dropped_total)"

stub "$ok200" 0
t_check "metric_count: present" "11|0" "$(res metric_count polls_total 'dev="b"')"
stub "$ok200" 0
t_check "metric_count: absent from a good scrape is 0" "0|0" "$(res metric_count polls_total 'dev="never"')"
stub $'\n'"000" 28
t_check "metric_count: a failed scrape is not 0" "|2" "$(res metric_count polls_total)"
stub "denied"$'\n'"401" 0
t_check "metric_count: a 401 is not 0" "|2" "$(res metric_count polls_total)"

# --- scrape_code -------------------------------------------------------------
stub "200" 0
t_check "scrape_code: 200" "200|0" "$(res scrape_code)"
stub "200" 0
RT_METRICS_TOKEN=tok scrape_code >/dev/null
t_check "scrape_code: the command shape" \
  "vm_exec victim curl -s -m 6 -H 'Authorization: Bearer tok' -o /dev/null -w '%{http_code}' 'http://127.0.0.1:9088/metrics'" \
  "$(cat "$work/cmd")"
stub "401" 0
t_check "scrape_code: 401" "401|0" "$(res scrape_code)"
stub "000" 28
t_check "scrape_code: a timeout prints 000 once (H6)" "000|0" "$(res scrape_code)"
stub "" 255
t_check "scrape_code: a dead ssh prints 000 (H7)" "000|0" "$(res scrape_code)"
stub "000000" 28
t_check "scrape_code: a doubled code is not a code" "000|0" "$(res scrape_code)"
stub "Connection refused" 7
t_check "scrape_code: text is not a code" "000|0" "$(res scrape_code)"

stub "200" 28
t_check "scrape_code: the code curl printed stands, whatever its exit" "200|0" "$(res scrape_code)"

# --- num_cmp / num_abs_lt ----------------------------------------------------
rc() {
  "$@" >/dev/null 2>&1
  echo $?
}
# positive
t_check "num_cmp: 3 -gt 2" "0" "$(rc num_cmp 3 -gt 2)"
t_check "num_cmp: 0.5 -lt 1" "0" "$(rc num_cmp 0.5 -lt 1)"
t_check "num_cmp: -5 -lt 0" "0" "$(rc num_cmp -5 -lt 0)"
t_check "num_cmp: 2 -ne 3" "0" "$(rc num_cmp 2 -ne 3)"
# negative
t_check "num_cmp: 2 -gt 3 is false" "1" "$(rc num_cmp 2 -gt 3)"
t_check "num_cmp: empty fails closed (H5)" "2" "$(rc num_cmp "" -gt 1)"
t_check "num_cmp: NaN fails closed (H4)" "2" "$(rc num_cmp NaN -lt 1)"
t_check "num_cmp: +Inf fails closed (H4)" "2" "$(rc num_cmp +Inf -gt 1)"
t_check "num_cmp: text fails closed" "2" "$(rc num_cmp abc -eq 0)"
t_check "num_cmp: an unknown op" "2" "$(rc num_cmp 1 '>' 0)"
t_check "num_cmp: a doubled sign" "2" "$(rc num_cmp --1 -lt 0)"
# boundary
t_check "num_cmp: 1e3 -eq 1000" "0" "$(rc num_cmp 1e3 -eq 1000)"
t_check "num_cmp: 1.2e+06 -gt 1000000" "0" "$(rc num_cmp 1.2e+06 -gt 1000000)"
t_check "num_cmp: equal is not -gt" "1" "$(rc num_cmp 5 -gt 5)"
t_check "num_cmp: equal is -ge" "0" "$(rc num_cmp 5 -ge 5)"
t_check "num_cmp: equal is -le" "0" "$(rc num_cmp 5 -le 5)"
t_check "num_cmp: .5 is a number" "0" "$(rc num_cmp .5 -lt 1)"
# corner
t_check "num_abs_lt: a large negative delta" "1" "$(rc num_abs_lt -99997 5)"
t_check "num_abs_lt: a small negative delta" "0" "$(rc num_abs_lt -2 5)"
t_check "num_abs_lt: the bound itself" "1" "$(rc num_abs_lt -5 5)"
t_check "num_abs_lt: a plus sign" "0" "$(rc num_abs_lt +2 5)"
t_check "num_abs_lt: empty fails closed" "2" "$(rc num_abs_lt "" 5)"
t_check "num_abs_lt: -NaN fails closed" "2" "$(rc num_abs_lt -NaN 5)"
t_check "num_abs_lt: --2 fails closed" "2" "$(rc num_abs_lt --2 5)"

# --- num_sub -------------------------------------------------------------------
# positive
t_check "num_sub: integers" "5|0" "$(res num_sub 7 2)"
t_check "num_sub: a negative result" "-5|0" "$(res num_sub 2 7)"
# negative
t_check "num_sub: empty fails closed" "|2" "$(res num_sub "" 2)"
t_check "num_sub: NaN fails closed" "|2" "$(res num_sub NaN 2)"
# boundary
t_check "num_sub: exponent form prints an integer" "1233567|0" "$(res num_sub 1.234567e+06 1000)"
t_check "num_sub: zero" "0|0" "$(res num_sub 3 3)"
# corner
t_check "num_sub: a fraction" "0.25|0" "$(res num_sub 0.5 0.25)"

# --- num_add / metric_sum_count ----------------------------------------------
t_check "num_add: integers" "9|0" "$(res num_add 7 2)"
t_check "num_add: a negative operand" "5|0" "$(res num_add 7 -2)"
t_check "num_add: an empty baseline fails closed" "|2" "$(res num_add "" 2500)"
t_check "num_add: exponent form" "1002500|0" "$(res num_add 1e+06 2500)"
stub "$ok200" 0
t_check "metric_sum_count: a fan-out" "42|0" "$(res metric_sum_count xtcp_tcp_dropped_total)"
stub "$ok200" 0
t_check "metric_sum_count: no child yet on a good scrape is 0" "0|0" "$(res metric_sum_count xtcp_s3_dropped_total)"
stub $'\n'"000" 28
t_check "metric_sum_count: a failed scrape is not 0" "|2" "$(res metric_sum_count xtcp_tcp_dropped_total)"


# --- a real exposition (testdata/victim-9088.prom, recorded from the victim
# daemon on the redteam VM; no token in it) ------------------------------------
REAL="$dir/testdata/victim-9088.prom"
# positive
t_check "real: an unlabelled gauge" "346|0" "$(prom "$REAL" xtcp_poll_sockets)"
t_check "real: function+variable labels pick one xtcp_counts child" "1.92547e+07|0" "$(prom "$REAL" xtcp_counts 'function="Netlinker"' 'variable="n"')"
t_check "real: a listener by class" "1|0" "$(prom "$REAL" xtcp2_listener_active 'class="metrics"')"
# negative
t_check "real: a prefix of a real name is absent (up_links vs up_links_delta)" "|1" "$(prom "$REAL" go_link_monitor_up_links)"
t_check "real: an unknown function label" "|1" "$(prom "$REAL" xtcp_counts 'function="NoSuch"')"
# boundary
t_check "real: a Go-client exponent counter feeds num_sub" "700|0" "$(res num_sub "$(prom_value xtcp_counts 'function="Netlinker"' 'variable="n"' <"$REAL")" 19254000)"
t_check "real: a ten-digit exponent value verbatim" "1.79669687825e+09|0" "$(prom "$REAL" process_start_time_seconds)"
# corner
t_check "real: xtcp_gauge is not xtcp_gauges" "5|0" "$(prom "$REAL" xtcp_gauge)"
t_check "real: the interface_problem fan-out sums to go_link_monitor_problems" "4|0" "$(res prom_sum go_link_monitor_interface_problem <"$REAL")"
stub "$(cat "$REAL")"$'\n'"200" 0
t_check "real: metric_get over the stubbed transport" "346|0" "$(res metric_get xtcp_poll_sockets)"


# --- goroutine_total / pprof_goroutines ---------------------------------------
gdump=$'goroutine profile: total 280\n1 @ 0x43e3ce 0x40a1b2\n#\t0x43e3cd\truntime.gopark+0xcd'
# positive
t_check "goroutine_total: the pprof header" "280|0" "$(res goroutine_total <<<"$gdump")"
stub "$gdump" 0
t_check "pprof_goroutines: the count over the stubbed transport" "280|0" "$(RT_METRICS_TOKEN=tok res pprof_goroutines)"
t_check "pprof_goroutines: the command shape (port 9090, quoted ?debug=1, token)" \
  "vm_exec victim curl -s -m 6 -H 'Authorization: Bearer tok' 'http://127.0.0.1:9090/debug/pprof/goroutine?debug=1'" \
  "$(cat "$work/cmd")"
# negative
t_check "goroutine_total: a 401 body" "|2" "$(res goroutine_total <<<"Unauthorized")"
t_check "goroutine_total: empty input" "|2" "$(res goroutine_total <<<"")"
stub "" 255
t_check "pprof_goroutines: a dead ssh is not 0 goroutines (rt-4-3's 50 -> 280 -> 0)" "|2" "$(res pprof_goroutines)"
# boundary
t_check "goroutine_total: total 0 is a real 0" "0|0" "$(res goroutine_total <<<"goroutine profile: total 0")"
stub "$gdump" 0
pprof_goroutines 9091 >/dev/null
t_check "pprof_goroutines: a port argument" "yes" \
  "$(if grep -qF "127.0.0.1:9091/debug/pprof" "$work/cmd"; then echo yes; else echo no; fi)"
# corner
t_check "goroutine_total: the header on line 2 only" "|2" "$(res goroutine_total <<<$'x\ngoroutine profile: total 9')"
stub "$gdump" 28
t_check "pprof_goroutines: a dump cut short after the header keeps its count" "280|0" "$(res pprof_goroutines)"
t_check "goroutine_total: a non-numeric total" "|2" "$(res goroutine_total <<<"goroutine profile: total 28x")"

t_done
