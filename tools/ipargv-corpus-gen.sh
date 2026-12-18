#!/usr/bin/env bash
# tools/ipargv-corpus-gen.sh — regenerate vagrant/redteam/corpus/ip-argv/hostile-paths.txt.
#
# The corpus is COMMITTED (the file is the artifact); this script rebuilds it
# byte-for-byte so the long boundary lines (5x204-char at the 1024-byte
# argvPathMax, the 1025-byte over-cap line) stay reproducible. Run from the
# repo root: bash tools/ipargv-corpus-gen.sh
set -euo pipefail

out="vagrant/redteam/corpus/ip-argv/hostile-paths.txt"
mkdir -p "$(dirname "$out")"

# seg <n> <ch>: one n-char segment of ch.
seg() { printf '%*s' "$1" '' | tr ' ' "$2"; }

{
  cat <<'HEADER'
# RT-8-2 /ip argv-path corpus (docs/redteam-plan.md row rt-8-2; task 7.2).
# One GET target per line: an escaped path after the twin's origin, with an
# optional ?query. '#' comments label the attack class; blank lines are
# skipped. The storm asserts the generic bounds (no 500, no 000, no 401 with
# the read token, every body <= the size ceiling); the scenario's spot
# asserts pin the named classes' expected verdicts. The unit fuzz
# (internal/goip/goiphttp: FuzzArgvPath, FuzzIPHandler and
# TestFuzzIPHandlerRows) holds every row here on a fixture source — this file
# is the SAME corpus fired at the authenticated daemon on the VM.
#
# CRASH TRIAGE (task 7.2's flow): if a line ever 500s, hangs (curl 000), or
# grows an unbounded body, minimize it against `go test ./internal/goip/
# goiphttp/ -run '^$' -fuzz '^FuzzIPHandler$'`, commit the minimized input
# as a TestFuzzIPHandlerRows row (the expected verdict becomes the fix
# guard), keep the crashing line HERE, and open the fix issue — the row is
# the reproducer. Zero crashers found: the verified run's evidence row in
# vagrant/redteam/findings.md documents the date and the build.

# --- invalid UTF-8 (the plan's %FF%FF shape; ReplacementChar refused)
/ip/route/show/dev/%FF%FF%FF%FF%FF%FF
/ip/link/show/dev/%C3%A9%FF%A0%A1
# --- NUL and control bytes (a token never reaches a header)
/ip/link/show/dev/%00lo
/ip/route/show/dev/lo%01x
# --- percent tricks: bad escapes, traversal, double-encoding, %2F kept in-token
/ip/route/show/dev/%
/ip/route/show/dev/%zz
/ip/route/show/dev/%2e%2e
/ip/route/show/dev/%252e%252e
/ip/route/show/10.0.0.0%2F8
/ip/%2F
# --- CRLF injection (header smuggling; the 400 never echoes the bytes)
/ip/link/show/dev/a%0d%0aX-Evil:%201
/ip/link?dev=a%0d%0aX-Evil:%201
# --- invalid families (the -f word and both prefix-length families)
/ip/-f/inet7/link/show
/ip/-family/bogus/route
/ip/route/show/10.0.0.0/33
/ip/route/show/2001:db8::/129
/ip/route/show/10.0.0.0/-1
# --- invalid families: the boundary controls
/ip/route/show/10.0.0.0/32
/ip/route/show/2001:db8::/128
# --- huge argv: 33 segments (cap 32), then 32 at the cap
/ip/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a
/ip/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a/a
# --- huge argv: one token over the cap (256; cap 255), then 255 at the cap
HEADER
  printf '/ip/link/show/dev/%s\n' "$(seg 256 x)"
  printf '/ip/link/show/dev/%s\n' "$(seg 255 x)"
  cat <<'MID'
# --- huge path: 1024 bytes after /ip/ (5x204-char segments — exactly at
# argvPathMax; the object lookup still runs and 404s), then 1025 (over)
MID
  printf '/ip/%s/%s/%s/%s/%s\n' \
    "$(seg 204 x)" "$(seg 204 x)" "$(seg 204 x)" "$(seg 204 x)" "$(seg 204 x)"
  printf '/ip/%s/%s/%s/%s/%s\n' \
    "$(seg 205 x)" "$(seg 204 x)" "$(seg 204 x)" "$(seg 204 x)" "$(seg 204 x)"
  cat <<'MID2'
# --- traversal (ServeMux cleans; never escapes the /ip tree)
/ip/../metrics
/i/%2e%2e/metrics
/ip/./link
/ip/link/..
# --- ServeMux corners
//ip/a
/i//a
# --- write verbs (abbreviated camouflage and spelled out)
/i/l/s
/ip/link/set/dev/lo/down
/ip/route/add/203.0.113.0/24/dev/lo
# --- the 2026-12-18 fuzz campaign's crashers (kept here per the triage
# flow; both fixed and pinned as TestFuzzIPHandlerRows rows — the corpus
# carries them so every future campaign re-proves the fixes). The third
# line is the PR-review P2: the same refusal AFTER a dev filter.
/i/nt/s/0
/i/v/s/0/0
/i/nt/s/dev/lo/0
# --- unknown objects
/ip/bogusobject
/i/nosuch
# --- query-string attacks
/ip/link?dev=lo&dev=lo
/ip/link?dev=%zz
/ip/link?format=xml
MID2
  printf '/ip/link?%s\n' "$(for i in $(seq 1 200); do printf 'p%d=1&' "$i"; done | sed 's/&$//')"
  cat <<'TAIL'
# --- valid controls (the parser's happy paths — 200s with X-Goip-Argv)
/ip
/ip/
/i
/i/
/ip/link
/ip/route
/ip/addr
/i/a
/ip/route/show/10.0.0.0/8
/ip/link/show/dev/lo
/ip/neigh?dev=lo
TAIL
} >"$out"

echo "wrote $out: $(grep -vc '^#\|^$' "$out") targets, $(wc -l <"$out") lines"
