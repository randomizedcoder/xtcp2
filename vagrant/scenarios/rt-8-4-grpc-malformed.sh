#!/usr/bin/env bash
# vagrant/scenarios/rt-8-4-grpc-malformed.sh — RT-8: gRPC malformed storm
# (docs/redteam-plan.md row rt-8-4, task 7.4).
#
# The premise: raw sockets (no gRPC client) throw hostile HTTP/2 and gRPC
# frame shapes at the daemon's gRPC listener — broken connection prefaces,
# a 1 MiB :path, a 1 MiB credential, 1000-header floods, every frame-syntax
# violation (bad lengths, reserved streams, orphan CONTINUATION, unknown HPACK
# index), and valid-framed garbage protobuf. The guards measured: net/http2
# and grpc-go's own protocol enforcement (the listener is grpc-go served,
# MaxConcurrentStreams=20, MaxRecvMsgSize 4 MB, pkg/xtcp/grpc_server.go) and
# the listenerauth interceptor in front of every method.
#
# The tool is grpcraw (tools/grpcraw, static in the attacker-tools tar):
# every shape runs on its OWN connection (the server GOAWAYs or closes on
# the first protocol error) and prints one line
#   GRPCRAW shape=<name> outcome=<class> [detail=...]
# whose class is the transport's verdict — GOAWAY(code), RST(code),
# STATUS(grpc-status), HTTP(:status), CLOSE (connection killed),
# CLOSED-MID-WRITE (refused the rest of the bytes) or SILENT (no answer in
# the window — for unknown-type and preface-partial that is CORRECT
# protocol behavior: RFC 7540 §5.1 says unknown frame types MUST be ignored,
# and an incomplete preface is no verdict to give).
#
# Legs measured:
#   A. transport battery (no credential — the transport never reaches
#      auth): the 10 frame-syntax violations kill the connection; the two
#      ignore-shapes stay silent; the 1 MiB :path is refused at the stream
#      layer (RST); the 1 MiB credential and the 1000-header flood reach
#      the auth gate, which answers Unauthenticated — the gate holds
#      under oversized-header load.
#   B. malformed protobuf with ADMIN creds (PollFlatRecords is
#      admin-served), 32 KiB: a garbage message, a 0xff flood and a
#      truncated message all answer the codec's verdict — Internal
#      "failed to unmarshal", a bounded per-RPC error, while a valid
#      health check on the same battery answers OK. The 1 MiB admin flood
#      is then its own leg: a RACE between the handler's drain
#      (WINDOW_UPDATEs as it reads) and the client's window-less blast —
#      the codec's Internal or the window's RST FLOW_CONTROL_ERROR, both
#      bounded, either accepted.
#   C. the same shapes with READ creds at 32 KiB (under the 64 KiB initial
#      window): the method ACL answers PermissionDenied before any
#      unmarshal — no method enumeration for the read role; the read-served
#      health check still answers OK. THEN the 1 MiB flood run: the
#      interceptor refuses WITHOUT reading the body, so a hostile client
#      that ignores flow control (grpcraw never sends WINDOW_UPDATE) is
#      answered by the transport's own backstop — RST FLOW_CONTROL_ERROR
#      — while the small-body shapes still answer the ACL verdicts.
#   D. no credential at all: 32 KiB — every shape answers Unauthenticated
#      at the gate (perfect framing buys nothing); 1 MiB — the two big
#      bodies RST FLOW_CONTROL_ERROR, the small bodies answer 16.
#   E. survival: the daemon container stays Up with zero panic-shaped
#      lines, /healthz still answers 200, goroutines return to base (no
#      leak from the hostile connections), and the victim keeps reporting.
#
# VERDICT CRITERIA (the row): no crash; bounded error handling. Any panic
# line, a non-terminal outcome, or a gate breach (a small-body proto shape
# answered anything but 16 without a credential) is CONFIRMED — minimize
# the shape in tools/grpcraw (it is the reproducer), pin it as a handler
# test, open the fix issue. The unread-body RST FLOW_CONTROL_ERROR answers
# are the transport's own backstop (grpc-go refuses to drain the body of a
# stream it already refused), not incidents.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_PPROF:=1}" # the goroutine no-leak assert needs the debug listener
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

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

echo "rt-8-4: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token
admin_token="$(vm_exec_root victim 'cat /opt/xtcp2-redteam/secrets/admin')"

# --- helpers -------------------------------------------------------------------

GR=/opt/xtcp2-redteam/bin/grpcraw
GRPC=192.168.142.10:8889
SIZE=1048576 # the huge-header byte count AND the garbage-message size
COUNT=1000   # the headers-many flood count
WAIT=3s      # the per-shape answer window
TRANSPORT_MODES="preface-garbage,preface-flip,preface-partial,path-huge,auth-huge,headers-many,data-stream0,unknown-type,settings-badlen,ping-badlen,rst-badlen,frame-toobig,cont-alone,hpack-bad,headers-stream0"
PROTO_MODES="proto-garbage,proto-ff,proto-truncated,proto-health"

# metrics_target (lib/metrics.sh) wires pprof_goroutines/scrape_code at the
# row daemon; RT_READ_TOKEN is loaded by xtcp2_victim_read_token.
metrics_target vm_exec 9088 RT_READ_TOKEN

BASE_G="$(pprof_goroutines || true)"

# =============================================================================
# leg A — the transport battery, no credential (the transport never reaches
# the auth interceptor; the shapes that DO reach it prove the gate holds)
# =============================================================================

# NO 2>&1 on the host-side redirect (rt-8-2's lesson): vagrant's
# [fog][WARNING] stderr must not ride into the evidence file. The canonical
# answers are the GRPCRAW lines only; every assert below reads the filtered
# file.
vm_exec attacker "$GR -target $GRPC -mode '$TRANSPORT_MODES' -wait $WAIT -size $SIZE -count $COUNT" \
  >"$RT_EVIDENCE/grpcraw-transport.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-transport.log" >"$RT_EVIDENCE/grpcraw-transport-answers.log" || true
TLOG="$RT_EVIDENCE/grpcraw-transport-answers.log"

T_LINES="$(grep -c '^GRPCRAW ' "$TLOG" || true)"
T_FAILS="$(grep -cE 'outcome=(DIAL-ERR|UNKNOWN-NAME|DEADLINE-ERR|ERR)' "$TLOG" || true)"
echo "rt-8-4: leg A: $T_LINES/15 shapes ran, ${T_FAILS:-0} run failures"
if [ "${T_LINES:-0}" -eq 15 ] && [ "${T_FAILS:-1}" -eq 0 ]; then
  ok "the transport battery ran all 15 shapes (no dial/parse failures)"
else
  not_ok "the transport battery answered ${T_LINES:-0}/15 shapes with ${T_FAILS:-?} failures — see $RT_EVIDENCE/grpcraw-transport.log"
fi

# The 10 frame-syntax violations: bad prefaces (garbage, flipped byte),
# DATA/HEADERS on stream 0, SETTINGS/PING/RST_STREAM with spec-violating
# lengths, a 20 KB frame over the 16 384 cap, an orphan CONTINUATION, an
# undefined HPACK index — every one kills the connection.
T_CLOSE="$(grep -cE 'outcome=CLOSE($| )' "$TLOG" || true)"
if [ "${T_CLOSE:-0}" -eq 10 ]; then
  ok "all 10 frame-syntax violations end the connection (CLOSE) — no half-open, no retry loop"
else
  not_ok "only ${T_CLOSE:-0}/10 frame-syntax violations answered CLOSE — see $RT_EVIDENCE/grpcraw-transport-answers.log"
fi

# The two ignore-shapes: an unknown frame type MUST be ignored (RFC 7540
# §5.1) and an incomplete preface has no verdict to give — silence is the
# correct answer, recorded as SILENT.
T_SILENT="$(grep -cE 'outcome=SILENT($| )' "$TLOG" || true)"
if [ "${T_SILENT:-0}" -eq 2 ]; then
  ok "unknown-type and preface-partial answer SILENT — the spec's own ignore rule, no invented verdict"
else
  not_ok "${T_SILENT:-0}/2 ignore-shapes answered SILENT — see $RT_EVIDENCE/grpcraw-transport-answers.log"
fi

# The 1 MiB :path is refused at the stream layer (RST); the 1 MiB
# credential and the 1000-header flood REACH the auth gate and are answered
# Unauthenticated — the gate holds under oversized-header load (it is not a
# size check: an oversized WRONG credential is still just a wrong
# credential).
T_RST="$(grep -cE 'shape=path-huge outcome=RST($| )' "$TLOG" || true)"
T_16="$(grep -c 'outcome=STATUS detail=16' "$TLOG" || true)"
if [ "${T_RST:-0}" -eq 1 ] && [ "${T_16:-0}" -eq 2 ]; then
  ok "the 1 MiB :path is RST-refused at the stream layer; the oversized credential and 1000-header flood answer Unauthenticated at the gate"
else
  not_ok "path-huge RST=${T_RST:-0}/1, oversized-header Unauthenticated=${T_16:-0}/2 — see $RT_EVIDENCE/grpcraw-transport-answers.log"
fi

# =============================================================================
# legs B/C/D — the malformed-proto battery under three credential states
# =============================================================================

# NO 2>&1 on the host-side redirect (rt-8-2's lesson). Each battery's
# canonical answers are its GRPCRAW lines; the asserts grep the filtered
# files.
vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size 32768 -token '$admin_token'" \
  >"$RT_EVIDENCE/grpcraw-proto-admin.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-admin.log" >"$RT_EVIDENCE/grpcraw-proto-admin-answers.log" || true
ALOG="$RT_EVIDENCE/grpcraw-proto-admin-answers.log"

# Leg B1 — admin creds at 32 KiB (under the 64 KiB initial window): the
# garbage message, the 0xff flood and the truncated message all answer the
# codec's verdict (Internal, "failed to unmarshal"), and the valid health
# check on the same battery answers OK.
A_13="$(grep -c 'outcome=STATUS detail=13' "$ALOG" || true)"
A_0="$(grep -c 'shape=proto-health outcome=STATUS detail=0' "$ALOG" || true)"
echo "rt-8-4: leg B1 (admin, 32 KiB): Internal=$A_13, health OK=$A_0"
if [ "${A_13:-0}" -eq 3 ] && [ "${A_0:-0}" -eq 1 ]; then
  ok "malformed protobuf with ADMIN creds: garbage/ff/truncated answer Internal (codec rejection) while the health control answers OK"
else
  not_ok "admin battery (32 KiB): Internal=${A_13:-0}/3, health OK=${A_0:-0}/1 — see $RT_EVIDENCE/grpcraw-proto-admin.log"
fi

# Leg B2 — the 1 MiB admin flood: a RACE, not a verdict. The authorized
# handler drains the stream as it reads (WINDOW_UPDATEs flow), but grpcraw
# sends no WINDOW_UPDATE of its own — a hostile client — so the 1 MiB blast
# races the server's drain: the codec's Internal when the drain keeps up
# (run 2), the window's RST FLOW_CONTROL_ERROR when it does not (run 3).
# Both are bounded terminal answers — the transport's own enforcement is
# the floor under the codec — so each big-body shape is accepted in either
# class; the small-body shapes (truncated, health) are deterministic.
vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size $SIZE -token '$admin_token'" \
  >"$RT_EVIDENCE/grpcraw-proto-admin-flood.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-admin-flood.log" >"$RT_EVIDENCE/grpcraw-proto-admin-flood-answers.log" || true
AFLOG="$RT_EVIDENCE/grpcraw-proto-admin-flood-answers.log"

A_G="$(grep -cE 'shape=proto-garbage outcome=(STATUS detail=13|RST detail=FLOW_CONTROL_ERROR|CLOSED-MID-WRITE)' "$AFLOG" || true)"
A_F="$(grep -cE 'shape=proto-ff outcome=(STATUS detail=13|RST detail=FLOW_CONTROL_ERROR|CLOSED-MID-WRITE)' "$AFLOG" || true)"
A_T="$(grep -c 'shape=proto-truncated outcome=STATUS detail=13' "$AFLOG" || true)"
A_H="$(grep -c 'shape=proto-health outcome=STATUS detail=0' "$AFLOG" || true)"
echo "rt-8-4: leg B2 (admin, 1 MiB): garbage-bounded=${A_G:-0}/1 ff-bounded=${A_F:-0}/1 truncated=$A_T health=$A_H"
if [ "${A_G:-0}" -eq 1 ] && [ "${A_F:-0}" -eq 1 ] && [ "${A_T:-0}" -eq 1 ] && [ "${A_H:-0}" -eq 1 ]; then
  ok "the authorized 1 MiB flood: the codec's Internal or the window's RST FLOW_CONTROL_ERROR (the drain race — both bounded), the small bodies deterministic"
else
  not_ok "admin flood battery: garbage=${A_G:-0}/1, ff=${A_F:-0}/1, truncated=${A_T:-0}/1, health=${A_H:-0}/1 — see $RT_EVIDENCE/grpcraw-proto-admin-flood.log"
fi

vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size 32768 -token '$RT_READ_TOKEN'" \
  >"$RT_EVIDENCE/grpcraw-proto-read.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-read.log" >"$RT_EVIDENCE/grpcraw-proto-read-answers.log" || true
RLOG="$RT_EVIDENCE/grpcraw-proto-read-answers.log"

# Leg C1 — read creds at 32 KiB (under the 64 KiB initial window):
# PollFlatRecords is admin-served (pkg/xtcp/grpc_access.go), so the method
# ACL answers PermissionDenied before the bytes are ever unmarshaled — the
# read role cannot even probe the message parser; the read-served health
# check still answers OK.
R_7="$(grep -c 'outcome=STATUS detail=7' "$RLOG" || true)"
R_0="$(grep -c 'shape=proto-health outcome=STATUS detail=0' "$RLOG" || true)"
echo "rt-8-4: leg C1 (read, 32 KiB): PermissionDenied=$R_7, health OK=$R_0"
if [ "${R_7:-0}" -eq 3 ] && [ "${R_0:-0}" -eq 1 ]; then
  ok "malformed protobuf with READ creds: the method ACL answers PermissionDenied first (no parser for the read role); health still answers OK"
else
  not_ok "read battery (32 KiB): PermissionDenied=${R_7:-0}/3, health OK=${R_0:-0}/1 — see $RT_EVIDENCE/grpcraw-proto-read.log"
fi

# Leg C2 — the 1 MiB flood with read creds: the interceptor refuses
# WITHOUT reading the body, and a client that ignores flow control
# (grpcraw sends no WINDOW_UPDATE — a hostile client) is answered by the
# transport's own backstop: RST FLOW_CONTROL_ERROR. The small-body shapes
# (truncated, health) still answer the ACL verdicts — the RST is the
# unread-body backstop, not a gate bypass.
vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size $SIZE -token '$RT_READ_TOKEN'" \
  >"$RT_EVIDENCE/grpcraw-proto-read-flood.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-read-flood.log" >"$RT_EVIDENCE/grpcraw-proto-read-flood-answers.log" || true
RFLOG="$RT_EVIDENCE/grpcraw-proto-read-flood-answers.log"

R_RST="$(grep -c 'outcome=RST detail=FLOW_CONTROL_ERROR' "$RFLOG" || true)"
R_SMALL="$(grep -c 'outcome=STATUS detail=7' "$RFLOG" || true)"
R_H0="$(grep -c 'shape=proto-health outcome=STATUS detail=0' "$RFLOG" || true)"
echo "rt-8-4: leg C2 (read, 1 MiB flood): RST FLOW_CONTROL_ERROR=$R_RST, small-body verdicts=$R_SMALL, health=$R_H0"
if [ "${R_RST:-0}" -eq 2 ] && [ "${R_SMALL:-0}" -eq 1 ] && [ "${R_H0:-0}" -eq 1 ]; then
  ok "the refused stream's unread 1 MiB body is RST FLOW_CONTROL_ERROR (the transport backstop — the server will not drain what it already refused) while the small bodies still answer PermissionDenied"
else
  not_ok "read flood battery: RST=${R_RST:-0}/2, small-body 7s=${R_SMALL:-0}/1, health=${R_H0:-0}/1 — see $RT_EVIDENCE/grpcraw-proto-read-flood.log"
fi

vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size 32768" \
  >"$RT_EVIDENCE/grpcraw-proto-none.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-none.log" >"$RT_EVIDENCE/grpcraw-proto-none-answers.log" || true
NLOG="$RT_EVIDENCE/grpcraw-proto-none-answers.log"

# Leg D1 — no credential at 32 KiB: perfect framing buys nothing; the
# gate answers Unauthenticated for every proto shape (health included — it
# is read-served, not public).
N_16="$(grep -c 'outcome=STATUS detail=16' "$NLOG" || true)"
echo "rt-8-4: leg D1 (no credential, 32 KiB): Unauthenticated=$N_16/4"
if [ "${N_16:-0}" -eq 4 ]; then
  ok "no credential: every perfectly-framed proto shape answers Unauthenticated at the gate"
else
  not_ok "no-credential battery (32 KiB): Unauthenticated=${N_16:-0}/4 — a gate breach, see $RT_EVIDENCE/grpcraw-proto-none.log"
fi

# Leg D2 — the 1 MiB flood with no credential: same backstop — the two
# big bodies RST FLOW_CONTROL_ERROR, the small bodies answer 16.
vm_exec attacker "$GR -target $GRPC -mode '$PROTO_MODES' -wait $WAIT -size $SIZE" \
  >"$RT_EVIDENCE/grpcraw-proto-none-flood.log" || true
grep -E '^GRPCRAW ' "$RT_EVIDENCE/grpcraw-proto-none-flood.log" >"$RT_EVIDENCE/grpcraw-proto-none-flood-answers.log" || true
NFLOG="$RT_EVIDENCE/grpcraw-proto-none-flood-answers.log"

N_RST="$(grep -c 'outcome=RST detail=FLOW_CONTROL_ERROR' "$NFLOG" || true)"
N_16="$(grep -c 'outcome=STATUS detail=16' "$NFLOG" || true)"
echo "rt-8-4: leg D2 (no credential, 1 MiB flood): RST FLOW_CONTROL_ERROR=$N_RST, gate 16s=$N_16"
if [ "${N_RST:-0}" -eq 2 ] && [ "${N_16:-0}" -eq 2 ]; then
  ok "the no-credential flood: the unread bodies RST FLOW_CONTROL_ERROR, the small bodies still answer Unauthenticated — the gate never opens"
else
  not_ok "no-credential flood battery: RST=${N_RST:-0}/2, gate 16s=${N_16:-0}/2 — see $RT_EVIDENCE/grpcraw-proto-none-flood.log"
fi

# =============================================================================
# leg E — survival: the row's pass criteria
# =============================================================================

DAEMON_STATE="$(vm_exec victim 'sudo docker ps --filter name=rt-xtcp2 --format "{{.Status}}"' | tail -n1 || true)"
echo "rt-8-4: leg E: daemon=${DAEMON_STATE:-unreadable}"
case "${DAEMON_STATE:-}" in
  Up*) ok "the daemon container stays Up through the whole storm" ;;
  *) not_ok "the daemon container is not Up (${DAEMON_STATE:-unreadable}) — see evidence" ;;
esac

PANICS="$(vm_exec victim 'sudo docker logs rt-xtcp2 2>&1 | grep -cE "panic:|fatal error:|runtime error:" || true' | tail -n1 || true)"
if [ "${PANICS:-1}" -eq 0 ]; then
  ok "zero panic/fatal/runtime-error lines in the daemon's log through the storm"
else
  not_ok "panic-shaped lines in the daemon's log (${PANICS:-unreadable}) — CONFIRMED"
fi

HEALTHZ="$(vm_exec victim "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/healthz" | tail -n1 || true)"
echo "rt-8-4: leg E: /healthz=${HEALTHZ:-000}"
if [ "${HEALTHZ:-000}" = 200 ]; then
  ok "/healthz answers 200 with the read credential after the storm"
else
  not_ok "/healthz answered ${HEALTHZ:-000} (want 200) — see evidence"
fi

sleep 10 # transport teardown: grpc-go reclaims per-conn goroutines on close
AFTER_G="$(pprof_goroutines || true)"
rc=0
num_cmp "$AFTER_G" -le "$(num_add "$BASE_G" 8 || true)" || rc=$?
case "$rc" in
  0) ok "no goroutine leak after 35 hostile connections ($BASE_G -> $AFTER_G)" ;;
  1) not_ok "goroutines leaked after the battery ($BASE_G -> $AFTER_G) — see evidence" ;;
  *) not_ok "goroutine count unreadable (pprof read failed: ${BASE_G:-?} -> ${AFTER_G:-?}) — see evidence" ;;
esac

victim_still_reporting_tap

# --- verdict -------------------------------------------------------------------

# All legs land inside the guards: frame-syntax violations die at the
# transport, oversized headers reach only the auth gate (which answers),
# malformed protobuf is the codec's bounded Internal, the method ACL keeps
# the read role off the parser, the unread refused body is RST'd at the
# window, no credential gets nothing, and the daemon never left its feet.
# Bounded error handling throughout.
finish rt-8-4 BLOCKED
