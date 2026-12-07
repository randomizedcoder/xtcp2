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
# Configuration (set once per scenario; a VAR=value prefix overrides one call):
#   RT_METRICS_EXEC     vm_exec (default) or vm_exec_root
#   RT_METRICS_VM       the VM name (default victim)
#   RT_METRICS_PORT     the loopback metrics port (default 9088)
#   RT_METRICS_TOKEN    a bearer token; empty means no Authorization header
#   RT_METRICS_TIMEOUT  curl -m seconds (default 6)
#
# Under `set -e`, call a guarded read as a condition:
#   if v="$(metric_get name)"; then … else not_ok "name sample missing"; fi
# shellcheck shell=bash

# _rt_metrics_curl <curl output options…>: run curl against the configured
# endpoint on the VM. Prints whatever the VM printed; never fails.
_rt_metrics_curl() {
  local exec="${RT_METRICS_EXEC:-vm_exec}" vm="${RT_METRICS_VM:-victim}"
  local port="${RT_METRICS_PORT:-9088}" t="${RT_METRICS_TIMEOUT:-6}" hdr=""
  if [ -n "${RT_METRICS_TOKEN:-}" ]; then
    hdr="-H 'Authorization: Bearer ${RT_METRICS_TOKEN}' "
  fi
  "$exec" "$vm" "curl -s -m $t ${hdr}$* http://127.0.0.1:$port/metrics" 2>/dev/null || true
}

# prom_value <name> [label-substring]: the first sample of the metric <name>
# in a Prometheus text exposition on stdin. The name must match exactly (it
# is followed by '{' or a blank), so `polls` never matches `polls_errors`.
# A label substring, if given, must occur inside the {…} label set. Prints the
# value field verbatim (sign, exponent, NaN, ±Inf) and never the optional
# timestamp after it. rc 0 when found, 1 when not.
prom_value() {
  awk -v n="$1" -v l="${2:-}" '
    /^[ \t]*#/ { next }
    index($0, n) == 1 {
      rest = substr($0, length(n) + 1)
      c = substr(rest, 1, 1)
      if (c == "{") {
        e = index(rest, "}")
        if (e == 0) next
        if (l != "" && index(substr(rest, 1, e), l) == 0) next
        rest = substr(rest, e + 1)
      } else if (c == " " || c == "\t") {
        if (l != "") next
      } else {
        next
      }
      sub(/^[ \t]+/, "", rest)
      split(rest, f, /[ \t]+/)
      if (f[1] == "") next
      print f[1]
      found = 1
      exit
    }
    END { exit(found ? 0 : 1) }
  '
}

# metrics_fetch: the exposition body on stdout, rc 0, only when the scrape
# answered 200. Anything else (401, 000 timeout, a dead ssh, no output)
# prints nothing and returns 2.
metrics_fetch() {
  local out code
  out="$(_rt_metrics_curl "-w '\\n%{http_code}'")"
  case "$out" in
    *$'\n'*) code="${out##*$'\n'}" ;;
    *) code="$out" ;;
  esac
  [ "$code" = "200" ] || return 2
  printf '%s\n' "${out%$'\n'*}"
}

# metric_get <name> [label-substring]: the guarded read. Prints the value
# (rc 0), or prints nothing and returns 1 (the scrape worked, the series is
# absent) or 2 (the scrape failed). Never prints a default.
metric_get() {
  local body
  body="$(metrics_fetch)" || return 2
  prom_value "$@" <<<"$body"
}

# metric_or_zero <name> [label-substring]: metric_get, with 0 for "missing"
# and "scrape failed". ONLY for a site where 0 makes the check fail (an
# "= 1" or "> 0" check); every caller says why in a comment. A check that
# passes on 0 uses metric_get.
metric_or_zero() {
  metric_get "$@" || echo 0
}

# scrape_code: the HTTP code of one fresh scrape, always three digits; 000
# for a timeout, a refused connection or a dead ssh. curl -w prints 000 on a
# timeout itself, so nothing here appends a second one.
scrape_code() {
  local c
  c="$(_rt_metrics_curl "-o /dev/null -w '%{http_code}'")"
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
