#!/usr/bin/env bash
# vagrant/scenarios/rt-8-3-fuzz-campaign.sh — RT-8: extended fuzz campaigns
# (docs/redteam-plan.md row rt-8-3, task 7.3).
#
# THE PREMISE: the fuzz targets exist (the unit suites carry 70+ across the
# tree: nlparity's datagram/segment/attr walkers, xtcpnl's parser family,
# goiphttp's argv/handler fuzzers, the linkmonitor/gobridge/dockermeta
# projections) but only run SHORT (the seed corpus pass in `go test`). The
# row asks for SUSTAINED campaigns (1 h+) with the VM-captured seeds —
# which are already the corpus: xtcpnl's targets seed from
# pkg/xtcpnl/testdata/<kernel>/… (the matrix-vm-all capture campaign — 19
# kernel-version dirs, 22k+ pcaps), nlparity's from the real request
# datagrams, goiphttp's from the committed rt-8-2 corpus's unit-held rows.
#
# THE DELIVERABLES (task 7.3): tools/fuzz-long.sh (discovers every target,
# splits the campaign time, exits 1 on a crasher — which Go lands in
# testdata/fuzz/<Target>/ for the triage flow), the fuzz-long flake app
# (`nix run .#fuzz-long` — the doc'd cron form), and the nightly GitHub
# Actions job (.github/workflows/fuzz-nightly.yml — 2 h by default, NOT in
# nix flake check, opens/comments ONE fuzz-nightly issue per failure run).
#
# THIS SCENARIO is the reproducible TAP artifact: a short in-VM-window
# campaign (RT83_SECONDS, default ~15 min across every target — the
# sustained 1 h+ shape is the nightly's), plus the wiring asserts: the
# discovery finds the row's named packages, the seed corpus is present,
# and the nightly job exists with its issue-on-failure step.
#
# VERDICT CRITERIA (the row): the campaign runs clean — every discovered
# target PASSES its slice; a crasher is CONFIRMED (its testdata/fuzz file
# is the reproducer; pin it as a regression row and keep the campaign
# green). A missing nightly job or an empty discovery is NA-shaped harness
# rot, not a product finding.
#
# EXPECT=BLOCKED: the campaign is green and the wiring exists.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT83_SECONDS="${RT83_SECONDS:-900}" # this scenario's campaign total (the nightly runs 7200)
RT83_FLOOR="${RT83_FLOOR:-10}"      # per-target floor seconds
RT83_TARGET_FLOOR="${RT83_TARGET_FLOOR:-50}" # discovery floor (73 as of 2026-12-18 — new targets only grow it)
RT83_KERNEL_FLOOR="${RT83_KERNEL_FLOOR:-15}"  # committed VM-capture kernel dirs (19 today)
RT83_PCAP_FLOOR="${RT83_PCAP_FLOOR:-20000}"   # committed capture pcaps (22,891 today)

# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/matrix.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/evidence.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/ssh.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/assert.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-8-3: evidence in $RT_EVIDENCE (campaign ${RT83_SECONDS}s across every discovered target)"

# =============================================================================
# leg 1 — discovery: every fuzz target in the tree
# =============================================================================

FUZZ_DRY_RUN=1 FUZZ_SECONDS="$RT83_SECONDS" FUZZ_MIN_PER="$RT83_FLOOR" \
  bash "$XTCP2_REPO_ROOT/tools/fuzz-long.sh" >"$RT_EVIDENCE/fuzz-targets.tsv" 2>"$RT_EVIDENCE/fuzz-discovery.log" || true

RT83_FOUND=$(grep -cP '^\S+\tFuzz' "$RT_EVIDENCE/fuzz-targets.tsv" || true)
if [ "${RT83_FOUND:-0}" -ge "$RT83_TARGET_FLOOR" ]; then
  ok "the discovery finds ${RT83_FOUND} fuzz targets (floor $RT83_TARGET_FLOOR — the campaign covers the whole tree, and a new target joins the night it lands)"
else
  not_ok "the discovery found only ${RT83_FOUND:-0} targets (floor $RT83_TARGET_FLOOR) — see $RT_EVIDENCE/fuzz-discovery.log"
fi

# The row's named packages are in the campaign: nlparity (the datagram
# walkers), xtcpnl (the parser family), goiphttp (the rt-8-2 surface).
for pkg in pkg/nlparity pkg/xtcpnl internal/goip/goiphttp; do
  if grep -qP "^github\\.com/randomizedcoder/xtcp2/${pkg#./}\\t" "$RT_EVIDENCE/fuzz-targets.tsv"; then
    ok "$pkg is in the campaign (the row's named target)"
  else
    not_ok "$pkg is missing from the discovery — the row's named package is not campaigned"
  fi
done

# =============================================================================
# leg 2 — the seeds: the VM-captured corpus is present
# =============================================================================

RT83_KERNELS=$(find "$XTCP2_REPO_ROOT/pkg/xtcpnl/testdata" -mindepth 1 -maxdepth 1 -type d | wc -l || true)
if [ "${RT83_KERNELS:-0}" -ge "$RT83_KERNEL_FLOOR" ]; then
  ok "the committed VM-capture corpus: ${RT83_KERNELS} kernel-version dirs in pkg/xtcpnl/testdata (floor $RT83_KERNEL_FLOOR — the matrix-vm-all campaign)"
else
  not_ok "only ${RT83_KERNELS:-0} kernel dirs in pkg/xtcpnl/testdata — the seed corpus is thin"
fi

RT83_PCAPS=$(find "$XTCP2_REPO_ROOT/pkg/xtcpnl/testdata" -name '*.pcap' | wc -l || true)
if [ "${RT83_PCAPS:-0}" -ge "$RT83_PCAP_FLOOR" ]; then
  ok "${RT83_PCAPS} capture pcaps seed the campaigns (floor $RT83_PCAP_FLOOR — xtcpnl's targets f.Add them directly)"
else
  not_ok "only ${RT83_PCAPS:-0} capture pcaps — the seed corpus is thin"
fi

# =============================================================================
# leg 3 — the campaign: every discovered target, a slice each
# =============================================================================

# The runner exits 1 on any crasher (Go has already written it to
# testdata/fuzz/<Target>/ — the reproducer). The whole campaign output is
# the evidence.
if FUZZ_SECONDS="$RT83_SECONDS" FUZZ_MIN_PER="$RT83_FLOOR" \
  bash "$XTCP2_REPO_ROOT/tools/fuzz-long.sh" \
  >"$RT_EVIDENCE/fuzz-campaign.log" 2>&1; then
  ok "the campaign is GREEN: every one of the ${RT83_FOUND} targets passed its slice (${RT83_SECONDS}s split, floor ${RT83_FLOOR}s)"
else
  not_ok "the campaign FAILED — a crasher landed in testdata/fuzz/<Target>/ (see $RT_EVIDENCE/fuzz-campaign.log); CONFIRMED: commit the reproducer and pin the regression"
fi
if grep -q "targets clean over" "$RT_EVIDENCE/fuzz-campaign.log"; then
  ok "the runner's own summary line is present ($(grep "targets clean over" "$RT_EVIDENCE/fuzz-campaign.log" | tail -n1))"
else
  not_ok "the campaign log has no clean summary — see $RT_EVIDENCE/fuzz-campaign.log"
fi

# =============================================================================
# leg 4 — the nightly wiring: the sustained campaign + the issue flow
# =============================================================================

WF="$XTCP2_REPO_ROOT/.github/workflows/fuzz-nightly.yml"
if [ -f "$WF" ]; then
  ok "the nightly job exists (.github/workflows/fuzz-nightly.yml — not in nix flake check)"
else
  not_ok ".github/workflows/fuzz-nightly.yml is missing — the sustained campaign has no CI home"
fi
if grep -q 'cron:' "$WF" && grep -q 'workflow_dispatch' "$WF"; then
  ok "the nightly runs on a cron AND on demand (workflow_dispatch)"
else
  not_ok "the nightly job is not scheduled"
fi
if grep -q "FUZZ_SECONDS.*7200\|default: \"7200\"" "$WF"; then
  ok "the nightly default is 7200s — a sustained 1 h+ campaign (the row's ask)"
else
  not_ok "the nightly default is not the sustained shape (grep FUZZ_SECONDS/7200)"
fi
if grep -q 'issues: write' "$WF" && grep -q "labels: \['fuzz-nightly'\]" "$WF"; then
  ok "a failure opens/comments ONE labeled issue (issues: write + the fuzz-nightly label — not one issue per night)"
else
  not_ok "the issue-on-failure step is not wired (issues: write + label)"
fi

# The flake app (the doc'd cron form): nix run .#fuzz-long.
if [ "$(nix eval --raw "$XTCP2_REPO_ROOT#apps.x86_64-linux.fuzz-long.type" 2>/dev/null || true)" = "app" ]; then
  ok "the fuzz-long flake app exists (nix run .#fuzz-long — the doc'd cron form)"
else
  not_ok "nix run .#fuzz-long is not wired — the flake app is missing"
fi

# BLOCKED: the campaign green on every discovered target, the seed corpus
# present, the nightly job wired. CONFIRMED is a crasher (the reproducer
# is testdata/fuzz/<Target>/ — commit it, pin the regression, keep the
# corpus line).
finish rt-8-3 BLOCKED
