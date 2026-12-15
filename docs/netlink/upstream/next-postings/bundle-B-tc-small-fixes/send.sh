#!/bin/sh
# [PATCH iproute2 0/9] tc: small fixes
# Prepared 2026-12-13, applies on iproute2 main ee771593 (retargeted 2026-12-15). SENT 2026-12-15 to netdev, cover Message-ID <20261215200559.1930298-1-dave.seddon.ca@gmail.com>; log in verify/sent.txt. Cover edited 2026-12-15: tests offered, not promised.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-tc-ematch-accept-a-match-that-ends-the-command-line.patch 0002-tc-filter-do-not-ask-for-a-parent-in-get-on-a-block.patch 0003-tc-flower-print-the-whole-pfcp-seid-in-JSON.patch 0004-tc-actions-stop-after-a-failed-get-or-delete.patch 0005-tc-police-say-why-rate-with-avrate-is-refused.patch 0006-tc-tbf-compute-the-burst-time-from-the-64-bit-rate.patch 0007-tc-red-send-max_P-0xffffffff-for-a-probability-of-1.patch 0008-tc-filter-refuse-a-pref-above-65535-in-show.patch 0009-tc-refuse-a-handle-that-is-not-a-number-for-basic-cg.patch 
