# vagrant/lib/metrics.sh — the one place scenarios read the victim's /metrics.
#
# Why this exists: every scenario used to carry its own `mval` (grep the
# series name as a substring, regex the last number, default to 0). A failed
# or empty scrape then read as 0, so a check whose passing answer was "about
# zero" passed on a MISSING metric (PR #406's P2, rt-11-13). The helpers here
# keep the three answers apart — a value, "series missing" and "scrape
# failed" — and never print a default unless the caller asks for one by name.
#
# Functions only: sourcing this file has no side effects, so
# vagrant/lib/tests/ can source it with a stubbed vm_exec and run it without
# a VM (no /dev/kvm needed).
#
# Configuration: set once per scenario with metrics_target; a VAR=value
# prefix on one call overrides it for that call:
#   RT_METRICS_EXEC     vm_exec (default) or vm_exec_root
#   RT_METRICS_VM       the VM name (default victim)
#   RT_METRICS_PORT     the loopback metrics port (default 9088)
#   RT_METRICS_TOKEN_VAR  the NAME of the variable holding the bearer token
#   RT_METRICS_TOKEN    a literal bearer token (wins over _VAR); with both
#                       empty there is no Authorization header
#   RT_METRICS_TIMEOUT  curl -m seconds (default 6)
#
# Under `set -e`, call a guarded read as a condition:
#   if v="$(metric_get name)"; then … else not_ok "name sample missing"; fi
# shellcheck shell=bash

# metrics_target <exec> <port> [token-variable] [timeout]: point the reads at
# one daemon. The token is passed by variable NAME and read at every call, so
# a scenario that re-reads RT_READ_TOKEN after a redeploy needs no second
# metrics_target:
#   metrics_target vm_exec 9088 RT_READ_TOKEN
#   metrics_target vm_exec_root 9317 "" 15
metrics_target() {
  RT_METRICS_EXEC="$1"
  RT_METRICS_PORT="$2"
  RT_METRICS_TOKEN_VAR="${3:-}"
  RT_METRICS_TIMEOUT="${4:-6}"
}

# _rt_metrics_curl <curl output options…>: run curl against the configured
# /metrics endpoint on the VM. Prints whatever the VM printed and returns
# the exit status (curl's, through ssh; 255 for a dead ssh).
_rt_metrics_curl() {
  _rt_daemon_curl "${RT_METRICS_PORT:-9088}" /metrics "$@"
}

# _rt_daemon_curl <port> <path> <curl output options…>: curl one loopback
# endpoint on the VM with the configured exec, VM, token and timeout. The
# exit status is NOT swallowed: curl prints -w's %{http_code} as 200 even
# when the transfer dies after the headers (a -m timeout mid-body is rc 28),
# so a caller parsing a body must check it (metrics_fetch does).
_rt_daemon_curl() {
  local exec="${RT_METRICS_EXEC:-vm_exec}" vm="${RT_METRICS_VM:-victim}"
  local port="$1" path="$2" t="${RT_METRICS_TIMEOUT:-6}" hdr=""
  shift 2
  local token="${RT_METRICS_TOKEN:-}" tv="${RT_METRICS_TOKEN_VAR:-}"
  if [ -z "$token" ] && [ -n "$tv" ]; then
    token="${!tv:-}"
  fi
  if [ -n "$token" ]; then
    hdr="-H 'Authorization: Bearer ${token}' "
  fi
  "$exec" "$vm" "curl -s -m $t ${hdr}${*:+$* }'http://127.0.0.1:$port$path'" 2>/dev/null
}

# _rt_prom <mode> <name> [label-substring…]: the awk behind prom_value and
# prom_sum. A sample line belongs to <name> only when the name is followed by
# '{' or a blank, so `polls` never matches `polls_errors_total`; every label
# substring must occur inside its {…} label set. The value is the field after
# the name and labels — never the optional timestamp after it.
_rt_prom() {
  local mode="$1" name="$2" labels=""
  shift 2
  if [ "$#" -gt 0 ]; then
    labels="$(printf '%s\034' "$@")"
  fi
  awk -v mode="$mode" -v n="$name" -v ls="$labels" '
    BEGIN { nl = split(ls, want, "\034") - 1 }
    /^[ \t]*#/ { next }
    index($0, n) == 1 {
      rest = substr($0, length(n) + 1)
      c = substr(rest, 1, 1)
      set = ""
      if (c == "{") {
        e = index(rest, "}")
        if (e == 0) next
        set = substr(rest, 1, e)
        rest = substr(rest, e + 1)
      } else if (c != " " && c != "\t") {
        next
      }
      for (i = 1; i <= nl; i++) if (index(set, want[i]) == 0) next
      sub(/^[ \t]+/, "", rest)
      split(rest, f, /[ \t]+/)
      if (f[1] == "") next
      found = 1
      if (mode == "first") { print f[1]; exit }
      sum += f[1]
    }
    END {
      if (!found) exit 1
      if (mode == "sum") print sum
    }
  '
}

# prom_value <name> [label-substring…]: the first matching sample's value,
# verbatim (sign, exponent, NaN, ±Inf), from an exposition on stdin. rc 0
# when found, 1 when not.
prom_value() {
  _rt_prom first "$@"
}

# prom_sum <name> [label-substring…]: the sum over every matching sample (a
# label fan-out such as reason="…"). rc 1 when no sample matched, so an
# absent family is not a sum of 0.
prom_sum() {
  _rt_prom sum "$@"
}

# metrics_fetch: the exposition body on stdout, rc 0, only when the scrape
# answered 200 AND the transfer completed. Anything else (401, 000 timeout,
# a dead ssh, no output, or a 200 whose body was cut short — curl rc != 0)
# prints nothing and returns 2: a truncated body would read its missing
# tail as absent series, which metric_count reports as 0.
metrics_fetch() {
  local out code
  out="$(_rt_metrics_curl "-w '\\n%{http_code}'")" || return 2
  case "$out" in
    *$'\n'*) code="${out##*$'\n'}" ;;
    *) code="$out" ;;
  esac
  [ "$code" = "200" ] || return 2
  printf '%s\n' "${out%$'\n'*}"
}

# metric_get <name> [label-substring…]: the guarded read. Prints the value
# (rc 0), or prints nothing and returns 1 (the scrape worked, the series is
# absent) or 2 (the scrape failed). Never prints a default.
metric_get() {
  local body
  body="$(metrics_fetch)" || return 2
  prom_value "$@" <<<"$body"
}

# metric_count <name> [label-substring…]: for a labelled counter or gauge
# child that only appears once it is first set (CounterVec/GaugeVec): absent
# from a GOOD scrape is a real 0. A failed scrape still prints nothing and
# returns 2 — so `x="$(metric_count …)" || true` leaves x empty, and a num_cmp
# on it fails closed.
metric_count() {
  local body
  body="$(metrics_fetch)" || return 2
  prom_value "$@" <<<"$body" || echo 0
}

# metric_sum_count <name> [label-substring…]: metric_sum for a fan-out whose
# children appear on first use (reason="…"): no child yet on a GOOD scrape is
# a real 0; a failed scrape prints nothing and returns 2.
metric_sum_count() {
  local body
  body="$(metrics_fetch)" || return 2
  prom_sum "$@" <<<"$body" || echo 0
}

# metric_or_zero <name> [label-substring…]: metric_get, with 0 for "missing"
# and "scrape failed". ONLY for a site where 0 makes the check fail (an
# "= 1" or "> 0" check); every caller says why in a comment. A check that
# passes on 0 uses metric_get.
metric_or_zero() {
  metric_get "$@" || echo 0
}

# metric_sum <name> [label-substring…]: prom_sum over a guarded scrape, with
# metric_get's rc contract (1 no sample matched, 2 the scrape failed).
metric_sum() {
  local body
  body="$(metrics_fetch)" || return 2
  prom_sum "$@" <<<"$body"
}

# goroutine_total: the "goroutine profile: total N" header of a pprof
# goroutine dump on stdin. Prints N (rc 0), or nothing and rc 2 when the
# first line is not that header (a 401 body, an empty read, HTML).
goroutine_total() {
  awk 'NR == 1 && /^goroutine profile: total [0-9]+$/ { print $4; ok = 1 }
       { exit } END { exit(ok ? 0 : 2) }'
}

# pprof_goroutines [port]: the daemon's live goroutine count from its pprof
# listener (default 9090), with the metrics_target exec, token and timeout.
# A failed read prints nothing and returns 2 — never a 0 that passes a "no
# goroutine leak" check (rt-4-3's 50 -> 280 -> 0 under host load).
pprof_goroutines() {
  # Only the first line is parsed: a dump cut short after the header (or the
  # SIGPIPE when goroutine_total stops reading) still has a valid count.
  { _rt_daemon_curl "${1:-9090}" '/debug/pprof/goroutine?debug=1' || true; } | goroutine_total
}

# scrape_code: the HTTP code of one fresh scrape, always three digits; 000
# for a timeout, a refused connection or a dead ssh. curl -w prints 000 on a
# timeout itself, so nothing here appends a second one.
scrape_code() {
  local c
  # The code is the answer here, whatever curl's exit: a timeout prints 000.
  c="$(_rt_metrics_curl "-o /dev/null -w '%{http_code}'" || true)"
  case "$c" in
    [0-9][0-9][0-9]) echo "$c" ;;
    *) echo 000 ;;
  esac
}

# num_cmp <a> <op> <b>: a numeric test for metric values, op one of -gt -ge
# -lt -le -eq -ne. Floats and exponents compare as numbers. rc 0 true, 1
# false, 2 when an operand is not a finite number (empty, NaN, Inf, text) or
# the op is unknown, so a check built on it fails closed instead of `[ -gt ]`
# erroring into its else branch.
num_cmp() {
  awk -v a="$1" -v op="$2" -v b="$3" '
    function isnum(x) { return x ~ /^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$/ }
    BEGIN {
      if (!isnum(a) || !isnum(b)) exit 2
      a += 0; b += 0
      if (op == "-gt") r = (a > b)
      else if (op == "-ge") r = (a >= b)
      else if (op == "-lt") r = (a < b)
      else if (op == "-le") r = (a <= b)
      else if (op == "-eq") r = (a == b)
      else if (op == "-ne") r = (a != b)
      else exit 2
      exit(r ? 0 : 1)
    }
  '
}

# _rt_arith <a> <+|-> <b>: prints a op b as %.15g (integral results print
# as integers); rc 2, printing nothing, when an operand is not a finite
# number. The Go client prints large values in exponent form (1.234567e+06),
# which bash $(( )) cannot read.
_rt_arith() {
  awk -v a="$1" -v op="$2" -v b="$3" '
    function isnum(x) { return x ~ /^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$/ }
    BEGIN {
      if (!isnum(a) || !isnum(b)) exit 2
      if (op == "+") printf "%.15g\n", a + b
      else if (op == "-") printf "%.15g\n", a - b
      else exit 2
    }
  '
}

# num_sub <a> <b>: a - b (a delta between two counter reads).
num_sub() {
  _rt_arith "$1" - "$2"
}

# num_add <a> <b>: a + b (a baseline plus a margin). An empty baseline is
# rc 2, not a silent 0 that loosens the bound.
num_add() {
  _rt_arith "$1" + "$2"
}

# num_abs_lt <a> <b>: |a| < b, with num_cmp's rc contract.
num_abs_lt() {
  local a="$1"
  case "$a" in
    -*) a="${a#-}" ;;
    +*) a="${a#+}" ;;
  esac
  case "$a" in
    -* | +*) return 2 ;;
  esac
  num_cmp "$a" -lt "$2"
}
