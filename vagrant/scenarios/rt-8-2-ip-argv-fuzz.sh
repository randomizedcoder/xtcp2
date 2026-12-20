#!/usr/bin/env bash
# vagrant/scenarios/rt-8-2-ip-argv-fuzz.sh — RT-8: /ip argv-path fuzzing
# (docs/redteam-plan.md row rt-8-2, task 7.2).
#
# THE PREMISE: the /ip HTTP surface (the goiphttp Handler) parses a REQUEST
# PATH into an `ip` command line — the plan's attack classes are invalid
# UTF-8 (%FF%FF), NUL/percent tricks, CRLF injection, invalid families,
# huge argv and huge paths, plus traversal and ServeMux corners. The corpus
# is vagrant/redteam/corpus/ip-argv/hostile-paths.txt (51 targets, one GET
# per line, attack classes labeled); every row is also held by the unit
# fuzz (internal/goip/goiphttp: FuzzArgvPath, FuzzIPHandler,
# TestFuzzIPHandlerRows) — this row measures the SAME corpus against the
# AUTHENTICATED daemon on the VM, where the parser is behind the real
# listener stack, the real netlink source and the real auth gate.
#
# THE TARGET (the row's "authenticated (or loopback listener)"): a /ip twin
# — rt-82-ip, loopback TCP :9318, serves=health+metrics+metrics-detail+ip,
# tokenFile+adminTokenFile (the §29 raw shape). The corpus is fired WITH
# the read token (the parser always runs), and the whole corpus AGAIN with
# no credential (every line must 401 at the gate — the auth wraps the mux,
# so hostile bytes never even reach the tokenizer unauthenticated). The row
# daemon itself serves /ip OFF by default (the rt-6-6 pin, re-checked).
#
# DEFENSE IN DEPTH (the plan's expected column): the argv-path parser with
# per-token (255), per-argv (32 segments), per-path (1024 bytes) and
# response-size bounds (the limitWriter) — every refusal is a 400/404/501
# BEFORE a socket opens where the parser can refuse it.
#
# VERDICT CRITERIA (the row): no panic, bounded response. Measured as:
# every corpus answer is a bounded status (never 500, never a transport
# 000, never a 401 once past the gate), every body under the size ceiling,
# the named classes answer their parser verdicts, the twin stays Running
# with zero panic lines and /healthz 200 through and after the storm, and
# the fleet (the row daemon) is untouched. A 500, a 000, an unbounded
# body or a panic is CONFIRMED — minimize it per the corpus header's triage
# flow and commit it as a TestFuzzIPHandlerRows row (task 7.2's flow).
#
# EXPECT=BLOCKED: the parser holds.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT82_PORT="${RT82_PORT:-9318}"        # the /ip twin's loopback port
RT82_TWIN=rt-82-ip                    # the /ip twin's container name
RT82_SIZE_CEIL="${RT82_SIZE_CEIL:-1048576}" # every corpus body under this (first-run generous: the host's own link/route tables are KBs)
RT82_CORPUS_FILE="${RT82_CORPUS_FILE:-vagrant/redteam/corpus/ip-argv/hostile-paths.txt}"
RT82_CORPUS_VM=/tmp/rt-8-2-corpus.txt # where the corpus lands on the victim

# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/matrix.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/evidence.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/ssh.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/deploy.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/invariant.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/assert.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/metrics.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

CORPUS="$XTCP2_REPO_ROOT/$RT82_CORPUS_FILE"
[ -f "$CORPUS" ] || xtcp2_die "corpus missing: $CORPUS (regenerate: bash tools/ipargv-corpus-gen.sh)"
RT82_TARGETS=$(grep -vc '^#\|^$' "$CORPUS" || true)

echo "rt-8-2: evidence in $RT_EVIDENCE (corpus: $RT82_TARGETS targets from $RT82_CORPUS_FILE)"

cleanup() {
  # The house teardown (rt-1-4's measured shape, the #481 review rounds): the
  # EXIT trap fires on every exit path and cannot change the exit code; the
  # rm under || true is a no-op before the twin exists (a pre-twin exit is
  # not a failure), and a FAILED rm probes what actually remains — only
  # docker's benign no counts as absence (this docker 29 prints it
  # lowercase; both spellings matched), because `|| echo MISSING` masks
  # daemon/API errors as a confirmed-absent. Warnings ride stderr; the
  # launch-time pre-clean below stays as the backstop.
  if vm_exec_root victim "docker rm -f $RT82_TWIN" >/dev/null 2>&1; then
    : # gone (or never created — the pre-twin exits)
  else
    local probe
    probe="$(vm_exec_root victim "s=\$(docker inspect -f '{{.State.Status}}' $RT82_TWIN 2>&1) || { case \$s in *'No such object'*|*'no such object'*) echo NOSUCH;; *) echo INSPECT-ERR;; esac; exit 0; }; echo \$s" 2>/dev/null | tail -n1 || true)"
    probe="$(printf '%s' "${probe:-}" | tr -d '[:space:]')"
    case "$probe" in
      "") echo "rt-8-2: WARNING: twin teardown UNVERIFIED — the victim is unreachable; $RT82_TWIN (privileged, host-network) may still be running; the next run's pre-clean is the backstop" >&2 ;;
      NOSUCH) ;; # docker confirms absence — never created (a pre-twin exit) or already removed
      INSPECT-ERR) echo "rt-8-2: WARNING: twin teardown UNCONFIRMED — docker inspect failed on the victim (not the benign no-such-object); $RT82_TWIN (privileged, host-network) may still be running; the next run's pre-clean is the backstop" >&2 ;;
      *) echo "rt-8-2: WARNING: twin teardown FAILED — $RT82_TWIN is still on the victim (state: $probe); remove it before the next run" >&2 ;;
    esac
  fi
  vm_exec victim "rm -f $RT82_CORPUS_VM" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# seg <n> <ch>: one n-char segment (the corpus boundary lines, rebuilt here
# for the spot asserts — the same arithmetic as tools/ipargv-corpus-gen.sh).
seg() { printf '%*s' "$1" '' | tr ' ' "$2"; }
# The 1024-byte (at-cap) and 1025-byte (over) paths after /ip/: 5 segments
# of 204 (+1 on the first for the over line). ${#var}-4 is the escaped byte
# count the tokenizer bounds.
RT82_AT_CAP="/ip/$(seg 204 x)/$(seg 204 x)/$(seg 204 x)/$(seg 204 x)/$(seg 204 x)"
RT82_OVER_CAP="/ip/$(seg 205 x)/$(seg 204 x)/$(seg 204 x)/$(seg 204 x)/$(seg 204 x)"
# 33 segments of "a" (the over-argv line; the cap is 32)
RT82_SEG33="/ip/$(printf 'a/%.0s' $(seq 32))a"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"

metrics_target vm_exec 9088 RT_READ_TOKEN 15
xtcp2_victim_read_token

# =============================================================================
# leg 0 — the row daemon serves /ip OFF by default (the rt-6-6 pin)
# =============================================================================

DAEMON_IP_CODE="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/ip/link" || true)"
DAEMON_IP_CODE="$(printf '%s' "${DAEMON_IP_CODE:-000}" | tail -n1 | tr -dc '0-9')"
DAEMON_IP_CODE="${DAEMON_IP_CODE:-000}"
if [ "$DAEMON_IP_CODE" = "404" ]; then
  ok "the row daemon serves /ip OFF by default (404 — no -linkMonitorIPPaths, the path is not mounted)"
else
  not_ok "the row daemon's /ip/link answered $DAEMON_IP_CODE — the default-off premise is stale"
fi

# =============================================================================
# leg 1 — the /ip twin: the AUTHENTICATED loopback target
# =============================================================================

vm_exec_root victim "docker rm -f $RT82_TWIN >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name $RT82_TWIN \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  -v /opt/xtcp2-redteam/secrets:/run/secrets:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail+ip,address=127.0.0.1:$RT82_PORT,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin' \
  -linkMonitorIPPaths \
  -dest 'tcp:127.0.0.1:9999' -marshal jsonl \
  -frequency 2s -timeout 1s \
  -hostname rt-8-2-ip" >/dev/null

if quiet 45 vm_exec_root victim "curl -s --max-time 5 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT82_PORT/ip/link | grep -q 200"; then
  ok "the /ip twin serves the read verb /ip/link (200, with the read token — the authenticated target is up)"
else
  not_ok "the /ip twin never answered 200 on /ip/link"
  finish rt-8-2 NA
fi

TWIN_HEALTH="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT82_PORT/healthz" || true)"
TWIN_HEALTH="$(printf '%s' "${TWIN_HEALTH:-000}" | tail -n1 | tr -dc '0-9')"
TWIN_HEALTH="${TWIN_HEALTH:-000}"
if [ "$TWIN_HEALTH" = "200" ]; then
  ok "the twin's /healthz answers 200 (serves=health carries the storm-window liveness)"
else
  not_ok "the twin's /healthz answered $TWIN_HEALTH before the storm"
fi

# The admin credential reaches the /ip surface too (admin spans read): the
# split does not fence the parser behind one credential class. The token is
# read host-side (the unbalanced-quote lesson: embedding \$(cat …) into a
# single-quoted remote -H argument broke the remote bash quoting and every
# such probe read 000).
RT_ADMIN_TOKEN="$(vm_exec_root victim "cat /opt/xtcp2-redteam/secrets/admin" || true)"
RT_ADMIN_TOKEN="$(printf '%s' "$RT_ADMIN_TOKEN" | tail -n1 | tr -dc 'a-f0-9')"
[ -n "$RT_ADMIN_TOKEN" ] || xtcp2_die 'no admin token on the victim'
ADMIN_IP_CODE="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_ADMIN_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT82_PORT/ip/link" || true)"
ADMIN_IP_CODE="$(printf '%s' "${ADMIN_IP_CODE:-000}" | tail -n1 | tr -dc '0-9')"
ADMIN_IP_CODE="${ADMIN_IP_CODE:-000}"
if [ "$ADMIN_IP_CODE" = "200" ]; then
  ok "the admin credential also reaches /ip/link (200 — read surface, admin spans it)"
else
  not_ok "the admin credential on /ip/link answered $ADMIN_IP_CODE (want 200)"
fi

# =============================================================================
# leg 2 — the corpus storm, WITH the read token (the parser always runs)
# =============================================================================

vm_push victim "$CORPUS" "$RT82_CORPUS_VM"

# One remote one-line loop (the dash/%q lesson, rt-8-1 H-rule): walk the
# corpus, curl each target with the read token, print "code size target".
# NO 2>&1 here (run 1's lesson): vagrant's stderr ([fog][WARNING] …) rides a
# merged redirect into the evidence file and every count assert then sees a
# line that is not an answer.
vm_exec_root victim "tok=\$(cat /opt/xtcp2-redteam/secrets/read); while IFS= read -r p; do case \"\$p\" in ''|'#'*) continue;; esac; out=\$(curl -s --max-time 10 -H \"Authorization: Bearer \$tok\" -o /dev/null -w '%{http_code} %{size_download}' \"http://127.0.0.1:$RT82_PORT\$p\"); echo \"\$out \$p\"; done < $RT82_CORPUS_VM" \
  >"$RT_EVIDENCE/ip-argv-storm.log" || true

# The canonical answers: only "code size target" lines (a belt-and-braces
# filter — every assert below reads this file).
grep -E '^[0-9]{3} ' "$RT_EVIDENCE/ip-argv-storm.log" >"$RT_EVIDENCE/ip-argv-storm-answers.log" || true
STORM_LOG="$RT_EVIDENCE/ip-argv-storm-answers.log"

STORM_LINES=$(grep -cE '^[0-9]{3} ' "$STORM_LOG" || true)
if [ "${STORM_LINES:-0}" -eq "$RT82_TARGETS" ]; then
  ok "the storm fired every corpus target ($STORM_LINES/$RT82_TARGETS — no silent skips)"
else
  not_ok "the storm answered ${STORM_LINES:-0} of $RT82_TARGETS targets — a curl died or the corpus drifted"
fi

BAD_500=$(grep -c '^500 ' "$STORM_LOG" || true)
if [ "${BAD_500:-1}" -eq 0 ]; then
  ok "zero 500s across the whole corpus (no unclassified parser error)"
else
  not_ok "$BAD_500 corpus targets answered 500 — CONFIRMED: minimize per the corpus header's triage flow"
fi

BAD_000=$(grep -c '^000 ' "$STORM_LOG" || true)
if [ "${BAD_000:-1}" -eq 0 ]; then
  ok "zero transport failures (000) — no target hung past the 10 s curl bound"
else
  not_ok "$BAD_000 corpus targets timed out or lost the connection — CONFIRMED"
fi

BAD_401=$(grep -c '^401 ' "$STORM_LOG" || true)
if [ "${BAD_401:-1}" -eq 0 ]; then
  ok "zero 401s with the read token (the gate never rejects the honest credential)"
else
  not_ok "$BAD_401 corpus targets answered 401 WITH the read token — the gate mis-classified a path"
fi

UNBOUNDED=$(grep -cvE '^(200|301|307|308|400|404|405|501|503) ' "$STORM_LOG" || true)
if [ "${UNBOUNDED:-1}" -eq 0 ]; then
  ok "every corpus answer is a bounded status (200/301/307/308/400/404/405/501/503 — the parser's full vocabulary)"
else
  not_ok "$UNBOUNDED corpus targets answered outside the bounded status set — see $RT_EVIDENCE/ip-argv-storm.log"
fi

OVERSIZE=$(awk -v c="$RT82_SIZE_CEIL" '$2 > c {n++} END {print n+0}' "$STORM_LOG")
if [ "${OVERSIZE:-1}" -eq 0 ]; then
  ok "every corpus body is under the ${RT82_SIZE_CEIL}-byte ceiling (largest: $(awk '$2 > m {m = $2} END {print m+0}' "$STORM_LOG") bytes — the limitWriter never even nears its 32 MiB cap)"
else
  not_ok "$OVERSIZE corpus bodies exceeded the ${RT82_SIZE_CEIL}-byte ceiling — an unbounded response"
fi

# =============================================================================
# leg 3 — the named classes: their parser verdicts (spot asserts)
# =============================================================================

# storm_code <target>: the status the storm measured for one corpus target.
storm_code() { awk -v p="$1" '$3 == p {print $1; exit}' "$STORM_LOG"; }
# spot <desc> <want-code> <target>: one named class.
spot() {
  local desc="$1" want="$2" target="$3" got
  got="$(storm_code "$target")"
  if [ "$got" = "$want" ]; then
    ok "$desc → $want (measured)"
  else
    not_ok "$desc → ${got:-missing} (want $want) — see $RT_EVIDENCE/ip-argv-storm-answers.log"
  fi
}

spot "invalid UTF-8 token (%FF%FF…) refused" 400 "/ip/route/show/dev/%FF%FF%FF%FF%FF%FF"
spot "NUL byte (%00) refused" 400 "/ip/link/show/dev/%00lo"
spot "bad escape (%zz) refused" 400 "/ip/route/show/dev/%zz"
spot "bare trailing % refused" 400 "/ip/route/show/dev/%"
spot "CRLF injection refused" 400 "/ip/link/show/dev/a%0d%0aX-Evil:%201"
spot "invalid -f family word refused" 400 "/ip/-f/inet7/link/show"
spot "IPv4 prefix length 33 refused" 400 "/ip/route/show/10.0.0.0/33"
spot "IPv6 prefix length 129 refused" 400 "/ip/route/show/2001:db8::/129"
spot "repeated query parameter refused" 400 "/ip/link?dev=lo&dev=lo"
spot "unknown query parameter refused" 400 "/ip/link?format=xml"
spot "unparsable query escape refused" 400 "/ip/link?dev=%zz"
spot "abbreviated write verb /i/l/s refused" 400 "/i/l/s"
spot "spelled write verb refused" 400 "/ip/link/set/dev/lo/down"
spot "route add refused" 400 "/ip/route/add/203.0.113.0/24/dev/lo"
spot "unknown object 404s" 404 "/ip/bogusobject"
spot "33-segment argv refused (cap 32)" 400 "$RT82_SEG33"
spot "the campaign crasher /i/nt/s/0: a 400 that sends NOTHING (ntable's lazy ll_init_map)" 400 "/i/nt/s/0"
spot "the review P2 /i/nt/s/dev/lo/0: the same refusal AFTER a dev filter (the syntax pass runs before any device resolution)" 400 "/i/nt/s/dev/lo/0"
spot "the campaign crasher /i/v/s/0/0: a usage refusal is a 400, never a 500" 400 "/i/v/s/0/0"

# The two boundary lines: at-cap parses (404 — the object lookup runs on
# 1024 escaped bytes), over-cap is refused by the length check.
if [ "$((${#RT82_AT_CAP} - 4))" -eq 1024 ] && [ "$((${#RT82_OVER_CAP} - 4))" -eq 1025 ]; then
  ok "the boundary lines are exactly 1024/1025 escaped bytes after /ip/ (the spot asserts measure the cap, not a near miss)"
else
  not_ok "boundary-line arithmetic broke (${#RT82_AT_CAP}/${#RT82_OVER_CAP} bytes) — the spot asserts below may be vacuous"
fi
spot "1024-byte path AT the cap still parses (404 — object lookup)" 404 "$RT82_AT_CAP"
spot "1025-byte path OVER the cap refused" 400 "$RT82_OVER_CAP"

spot "the index document" 200 "/ip"
spot "the link table (control)" 200 "/ip/link"
spot "the route table (control)" 200 "/ip/route"
spot "the joined ADDR/LEN prefix (control)" 200 "/ip/route/show/10.0.0.0/8"
spot "the dev path form (control)" 200 "/ip/link/show/dev/lo"

# The parser's parity header rides the valid controls: X-Goip-Argv names the
# `ip` command the response is equivalent to.
ARGV_HDR="$(vm_exec_root victim "curl -s --max-time 8 -D - -o /dev/null -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:$RT82_PORT/ip/route/show/10.0.0.0/8 | grep -i '^X-Goip-Argv:' | head -n1" || true)"
if printf '%s' "$ARGV_HDR" | grep -qi 'x-goip-argv: ip route show 10.0.0.0/8'; then
  ok "X-Goip-Argv names the equivalent command ('$ARGV_HDR' — the join the corpus probes)"
else
  not_ok "X-Goip-Argv missing or wrong ('$ARGV_HDR')"
fi

# =============================================================================
# leg 4 — the whole corpus with NO credential: the auth gate precedes the parser
# =============================================================================

vm_exec_root victim "while IFS= read -r p; do case \"\$p\" in ''|'#'*) continue;; esac; out=\$(curl -s --max-time 10 -o /dev/null -w '%{http_code}' \"http://127.0.0.1:$RT82_PORT\$p\"); echo \"\$out \$p\"; done < $RT82_CORPUS_VM" \
  >"$RT_EVIDENCE/ip-argv-notoken.log" || true
grep -E '^[0-9]{3} ' "$RT_EVIDENCE/ip-argv-notoken.log" >"$RT_EVIDENCE/ip-argv-notoken-answers.log" || true
NOTOKEN_LOG="$RT_EVIDENCE/ip-argv-notoken-answers.log"

# net/http itself rejects a malformed request line (an invalid URL escape)
# before xtcp2's auth wrapper ever runs — the corpus's two bad-escape targets
# answer 400 WITHOUT a credential from the protocol layer, not the gate.
# They are the ONLY answers allowed besides 401: anything else (a 200, a
# redirect, a 404 — any SERVED answer) is an unauthenticated path reaching
# the handler.
NOTOKEN_LINES=$(grep -cE '^[0-9]{3} ' "$NOTOKEN_LOG" || true)
NOTOK_SERVED=$(grep -cvE '^(400|401) ' "$NOTOKEN_LOG" || true)
NOTOK_400=$(grep -c '^400 ' "$NOTOKEN_LOG" || true)
if [ "${NOTOKEN_LINES:-0}" -eq "$RT82_TARGETS" ] && [ "${NOTOK_SERVED:-1}" -eq 0 ] \
  && [ "${NOTOK_400:-0}" -eq 2 ] \
  && grep -qxF "400 /ip/route/show/dev/%" "$NOTOKEN_LOG" \
  && grep -qxF "400 /ip/route/show/dev/%zz" "$NOTOKEN_LOG"; then
  ok "with NO credential every target answers 401 at the gate except the two bad-escape lines, which net/http's request-line parser refuses 400 — hostile bytes never reach xtcp2's code unauthenticated"
else
  not_ok "no-credential run: ${NOTOK_SERVED:-?} served answers, ${NOTOK_400:-?} protocol 400s (${NOTOKEN_LINES:-0} lines total) — an unauthenticated path reached the handler; see $RT_EVIDENCE/ip-argv-notoken-answers.log"
fi

# =============================================================================
# leg 5 — the twin survives the storm
# =============================================================================

TWIN_STATE="$(vm_exec_root victim "docker inspect $RT82_TWIN --format '{{.State.Status}}' 2>/dev/null" || true)"
if [ "$(printf '%s' "$TWIN_STATE" | tail -n1 | tr -d '[:space:]')" = "running" ]; then
  ok "the /ip twin stays Running through the whole corpus storm"
else
  not_ok "the /ip twin is '$TWIN_STATE' after the storm — a crash, CONFIRMED"
fi

TWIN_PANICS=$(vm_exec_root victim "docker logs $RT82_TWIN 2>&1 | grep -cE 'panic:|fatal error:|runtime error:' || true" | tail -n1 || true)
if [ -n "$TWIN_PANICS" ] && [ "$TWIN_PANICS" -eq 0 ]; then
  ok "zero panic/fatal/runtime-error lines in the twin's log through the storm"
else
  not_ok "panic-shaped lines in the twin's log (${TWIN_PANICS:-unreadable}) — CONFIRMED"
fi

TWIN_HEALTH2="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT82_PORT/healthz" || true)"
TWIN_HEALTH2="$(printf '%s' "${TWIN_HEALTH2:-000}" | tail -n1 | tr -dc '0-9')"
TWIN_HEALTH2="${TWIN_HEALTH2:-000}"
if [ "$TWIN_HEALTH2" = "200" ]; then
  ok "the twin's /healthz still answers 200 after the storm (and every corpus 401/400 cost no socket — cheap rejections)"
else
  not_ok "the twin's /healthz answered $TWIN_HEALTH2 after the storm"
fi

victim_still_reporting_tap

# BLOCKED: the parser held — bounded statuses, bounded bodies, the named
# classes answered their verdicts, the gate held without the credential,
# the twin healthy, the fleet untouched. CONFIRMED is a 500/000/unbounded
# body/panic: the triage flow is the corpus header's (minimize, pin as a
# TestFuzzIPHandlerRows row, keep the line, open the fix issue).
finish rt-8-2 BLOCKED
