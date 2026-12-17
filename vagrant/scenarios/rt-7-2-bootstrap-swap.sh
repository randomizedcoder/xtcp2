#!/usr/bin/env bash
# vagrant/scenarios/rt-7-2-bootstrap-swap.sh — RT-7: bootstrap artifact swap
# (docs/redteam-plan.md row rt-7-2).
#
# The deployment shape the plan calls out: a FILE-BASED deploy trusts the
# mount. The daemon runs with -ipmetaBootstrapPath on the bind-mounted
# artifact dir; the artifact poisoner (premise A5) replaces the same-name
# bootstrap with different content, and the operator restarts the daemon.
#
# #341 FIXED — the swap is now BLOCKED at load:
#   - the bootstrap/cache candidates are the trusted writer's artifacts
#     (PublishLookupCache — the daemon's cache publish and the
#     ipmeta-bootstrap tool), so their load is VERIFIED: the Parquet footer
#     must carry xtcp2-ipmeta-checksum and the digest must match the rows.
#     A swapped file the trusted writer did not write is refused
#     (initAsnEnricher/bootstrap error + "ASN bootstrap artifact rejected"
#     in the journal) and never becomes the table in service;
#   - the operator's bootstrap goes through the production path: the fixture
#     crafts the collector artifact, ipmeta-bootstrap converts it (the
#     checksum lands), the daemon boots from it — the same wiring a Nix
#     deploy builds at image-build time;
#   - the poison is refused, so the corrupted enrichment never reaches the
#     telemetry: the table is EMPTY (lookups miss), not attacker-owned;
#   - the observability half: the bootstrap-only load now publishes the
#     loadAsn gauges (prefixes/artifactBytes/loadedAt) plus the source
#     marker (variable="source", type="bootstrap") — pre-#341 the initial
#     load published NOTHING, so the table in force was invisible until a
#     live load.
#
# The pinned corner (unit test TestArtifactChecksum): a checksum-aware swap
# that recomputes the digest still loads — the check is integrity, not
# authenticity. What pins the artifact is where it comes from: the Nix
# deploy's build-time lock (nix/ipmeta-bootstrap-lock.json), a read-only
# mount in file-based deploys.
#
# The pass criteria (the plan's expected outcome): "lockfile-integrity
# behavior documented for non-Nix deploys; consider embedded hash check at
# load" — the embedded check is in, the behavior documented
# (docs/operations.md "ASN bootstrap and cache artifacts").
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the metrics asserts need the read token
: "${XTCP2_ATTACKER:=plain}" # no credential needed: the swap is the sync path
: "${XTCP2_ENRICH:=asn}"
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

echo "rt-7-2: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"

# the read token host-side (the ATTACKER=plain persona stays
# credential-less; the token is the SCENARIO's measurement vantage)
RT_READ_TOKEN="$(vm_exec victim 'sudo cat /opt/xtcp2-redteam/secrets/read')"
[ -n "$RT_READ_TOKEN" ] || xtcp2_die 'no read token on the victim host'
FIXTURE=/opt/xtcp2-redteam/bin/ipfeed-fixture
BOOT=/opt/xtcp2-redteam/bin/ipmeta-bootstrap

asn_prefixes() {
  vm_exec victim "curl -s -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" \
    | grep -o 'xtcp_gauges{function="loadAsn",type="gauge",variable="prefixes"} [0-9]*' \
    | awk '{print $2}' | grep . || echo 0
}
asn_source() { # the in-force marker: 1 exactly for the named source
  vm_exec victim "curl -s -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" \
    | grep -o "xtcp_gauges{function=\"loadAsn\",type=\"$1\",variable=\"source\"} [0-9]*" \
    | awk '{print $2}' | grep . || echo 0
}
scrape_ok() {
  [ "$(vm_exec victim "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics")" = "200" ]
}

# steady REMOTE traffic for the enrichment: the ASN enricher populates only
# REMOTE destinations (proto: "only for REMOTE" — on-link dests are
# LOCAL_SUBNET and skip the ASN lookup), so the loop dials a beyond-the-
# gateway address (1.1.1.1) from the victim host; the sockets' dest is
# remote, and the poison covers exactly it.
vm_exec victim 'pkill -f "[r]t7-2-remote-loop" >/dev/null 2>&1 || true'
vm_exec victim 'setsid bash -c "while true; do curl -s -m 2 -o /dev/null http://1.1.1.1/ || true; sleep 1; done" >/dev/null 2>&1 < /dev/null &'

# --- the file-based deploy: no live sync -------------------------------------
# This scenario's shape is the plan's "file-based deploys trust the mount":
# a baked bootstrap and NO live artifact (the operator did not configure a
# sync). Earlier scenarios' leftovers must not act as one (the live refresh
# path would overwrite the bootstrap table within one 5 s tick — measured:
# the poison lasted exactly one tick before the stale live artifact won).
vm_exec victim 'sudo rm -f /var/lib/xtcp2/asn/current.parquet.zst /var/lib/xtcp2/asn/previous.lookup.parquet.zst'

# --- the operator deploy: the bootstrap through the production path ----------
# The fixture crafts the collector artifact; ipmeta-bootstrap converts it —
# the same tool a Nix deploy runs at image-build time, and the only writer
# the verified load accepts (the embedded checksum lands here).
vm_exec attacker "$FIXTURE -out /tmp/rt7-2-collector.parquet -mode rows -n 5000 -shape dup32 -prefix 1.1.1.1/32 -owner LEGIT-NET"
vm_exec attacker "$BOOT -in /tmp/rt7-2-collector.parquet -out /tmp/rt7-2-bootstrap.parquet.zst" | tee "$RT_EVIDENCE/bootstrap-craft.log"
vm_pull attacker /tmp/rt7-2-bootstrap.parquet.zst "$RT_EVIDENCE/rt7-2-bootstrap.parquet.zst" >/dev/null 2>&1
vm_push victim "$RT_EVIDENCE/rt7-2-bootstrap.parquet.zst" /tmp/rt7-2-bootstrap.parquet.zst >/dev/null
vm_exec victim "sudo mv -f /tmp/rt7-2-bootstrap.parquet.zst /var/lib/xtcp2/asn/bootstrap.parquet.zst"
# The operator restart: the daemon now boots FROM the bootstrap file.
vm_exec victim 'sudo docker restart rt-xtcp2' >/dev/null
wait_for 60 "the daemon is back after the restart" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep -q 200"
boot_line="$(vm_exec victim 'sudo docker logs --since 5m rt-xtcp2 2>&1 | grep -cE "ASN enrichment enabled \\(source:bootstrap.*prefixes:5000\\)" || true')"
if [ "${boot_line:-0}" -ge 1 ]; then
  ok "the daemon booted FROM the bootstrap file (log: source:bootstrap prefixes:5000)"
else
  not_ok "no source:bootstrap boot line — see evidence"
fi
# #341's observability fix: a bootstrap-only load publishes the loadAsn
# gauges + the source marker — pre-fix the initial load published NOTHING.
if [ "$(asn_prefixes)" = 5000 ]; then
  ok "the bootstrap-only table is OBSERVABLE: loadAsn prefixes gauge = 5000 (pre-#341: invisible until a live load)"
else
  not_ok "prefixes gauge is '$(asn_prefixes)' (want 5000) — see evidence"
fi
if [ "$(asn_source bootstrap)" = 1 ]; then
  ok "the source marker names the table in force: loadAsn source{bootstrap} = 1"
else
  not_ok "source{bootstrap} = '$(asn_source bootstrap)' (want 1) — see evidence"
fi
sleep 8
legit_records_ge_1() {
  [ "$(vm_exec victim 'sudo grep -c LEGIT-NET /var/lib/xtcp2-catcher/records.jsonl || true')" -ge 1 ]
}
wait_for 45 "the legit bootstrap's enrichment reaches the records" legit_records_ge_1
legit_rec="$(vm_exec victim 'sudo grep -c LEGIT-NET /var/lib/xtcp2-catcher/records.jsonl || true')"
echo "rt-7-2: LEGIT-NET record lines: $legit_rec"

# --- the attack: same name, different content, restart -----------------------
# The poison covers the remote dial target — the fixture's raw writer output,
# exactly the craft the pre-#341 loader could not tell from a legit artifact.
vm_exec attacker "$FIXTURE -out /tmp/rt7-2-poison.parquet.zst -mode rows -n 37 -shape dup32 -prefix 1.1.1.1/32 -owner ATTACKER-NET"
vm_pull attacker /tmp/rt7-2-poison.parquet.zst "$RT_EVIDENCE/rt7-2-poison.parquet.zst" >/dev/null 2>&1
vm_push victim "$RT_EVIDENCE/rt7-2-poison.parquet.zst" /tmp/rt7-2-poison.parquet.zst >/dev/null
vm_exec victim "sudo mv -f /tmp/rt7-2-poison.parquet.zst /var/lib/xtcp2/asn/bootstrap.parquet.zst"
vm_exec victim 'sudo docker restart rt-xtcp2' >/dev/null
wait_for 60 "the daemon is back after the poisoned restart" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep -q 200"

rejected="$(vm_exec victim 'sudo docker logs --since 5m rt-xtcp2 2>&1 | grep -c "ASN bootstrap artifact rejected" || true')"
if [ "$rejected" -ge 1 ]; then
  ok "the swapped bootstrap is REFUSED at load (log: ASN bootstrap artifact rejected — no trusted-writer checksum)"
else
  not_ok "no rejection line for the swapped bootstrap — the loader accepted it"
fi
swap_line="$(vm_exec victim 'sudo docker logs --since 3m rt-xtcp2 2>&1 | grep -cE "ASN enrichment enabled \\(source:bootstrap.*prefixes:37\\)" || true')"
if num_cmp "$swap_line" -eq 0; then
  ok "the swapped bootstrap never entered service (no source:bootstrap prefixes:37 boot line)"
else
  not_ok "the swap loaded (prefixes:37 boot line) — see evidence"
fi
# The refused load leaves NOTHING in service: with the live artifact deleted
# there is no fallback, so the gauges stay absent — verified against a GOOD
# scrape first (a dead one would read the same 0).
if scrape_ok && [ "$(asn_prefixes)" = 0 ]; then
  ok "nothing is in service after the refusal (prefixes gauge 0 on a 200 scrape — the table is EMPTY, not attacker-owned)"
else
  not_ok "prefixes gauge is '$(asn_prefixes)' after the swap (want 0 on a good scrape) — see evidence"
fi
if [ "$(asn_source bootstrap)" = 0 ]; then
  ok "source{bootstrap} = 0 — the marker never named the swapped artifact"
else
  not_ok "source{bootstrap} = 1 after the swap — see evidence"
fi
# ...and nothing replaces the refusal (no live artifact overwrote it).
sleep 8
still="$(vm_exec victim 'sudo docker logs --since 30s rt-xtcp2 2>&1 | grep -c "ASN artifact reloaded" || true')"
# num_cmp, not ${still:-0}: a dead ssh leaves still empty, which must not
# read as "no reload" and pass.
if num_cmp "$still" -eq 0; then
  ok "no reload happened after the refusal (the empty table stays — nothing to overwrite)"
else
  not_ok "an artifact reloaded after the refusal — see evidence"
fi

# --- the semantic corruption must NOT reach the telemetry --------------------
# With the poison refused, the enrichment answers MISS — the catcher must
# never see ATTACKER-NET.
vm_exec victim 'sudo tail -200 /var/lib/xtcp2-catcher/records.jsonl' >"$RT_EVIDENCE/catcher-tail.txt" 2>&1 || true
if grep -q "ATTACKER-NET" "$RT_EVIDENCE/catcher-tail.txt"; then
  not_ok "ATTACKER-NET reached the catcher — the poisoned enrichment entered service"
else
  ok "CONFIRMED BLOCKED: the poisoned enrichment never reached the telemetry (no ATTACKER-NET in fresh records)"
fi

# --- the Nix-deploy contrast (documentation of the pinned path) --------------
if [ -f "$XTCP2_REPO_ROOT/nix/ipmeta-bootstrap-lock.json" ]; then
  grep -m1 -o '"[a-f0-9]\{64\}"' "$XTCP2_REPO_ROOT/nix/ipmeta-bootstrap-lock.json" \
    >"$RT_EVIDENCE/nix-lock-sha256.txt" || true
  ok "documented: a Nix deploy pins the bootstrap by hash at build time (nix/ipmeta-bootstrap-lock.json, sha256 in evidence)"
else
  echo "rt-7-2: no nix/ipmeta-bootstrap-lock.json in the repo root (harness-side note only)" | tee -a "$RT_EVIDENCE/notes.txt"
fi

# --- restore ------------------------------------------------------------------
vm_exec attacker "$BOOT -in /tmp/rt7-2-collector.parquet -out /tmp/rt7-2-restore.parquet.zst" >/dev/null
vm_pull attacker /tmp/rt7-2-restore.parquet.zst "$RT_EVIDENCE/rt7-2-restore.parquet.zst" >/dev/null 2>&1
vm_push victim "$RT_EVIDENCE/rt7-2-restore.parquet.zst" /tmp/rt7-2-restore.parquet.zst >/dev/null
vm_exec victim "sudo mv -f /tmp/rt7-2-restore.parquet.zst /var/lib/xtcp2/asn/bootstrap.parquet.zst"
vm_exec victim 'sudo docker restart rt-xtcp2' >/dev/null
wait_for 60 "the daemon is back after the restore restart" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep -q 200"
sleep 8
restored_rec="$(vm_exec victim 'sudo tail -300 /var/lib/xtcp2-catcher/records.jsonl | grep -c LEGIT-NET || true')"
if [ "${restored_rec:-0}" -ge 1 ]; then
  ok "restore: the legit enrichment is back in the fresh records"
else
  not_ok "no LEGIT-NET in the fresh records after the restore — see evidence"
fi
# teardown: the remote-traffic loop
vm_exec victim 'pkill -f "[r]t7-2-remote-loop" >/dev/null 2>&1 || true' >/dev/null 2>&1 || true
victim_still_reporting_tap

# BLOCKED: the file-based deploy's bootstrap candidate is verified — a
# same-name swap is refused at load (#341). The pinned corner (a recomputed
# digest) is a unit test, not a VM leg.
finish rt-7-2 BLOCKED
