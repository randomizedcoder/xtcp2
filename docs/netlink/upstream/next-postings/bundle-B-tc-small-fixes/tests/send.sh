#!/bin/sh
# [PATCH iproute2 0/3] testsuite: tests for the tc small fixes
# Prepared 2026-12-13, applies on iproute2 main ee771593 (retargeted 2026-12-15). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-testsuite-add-tc-filter-get-on-a-block-and-flower-pf.patch 0002-testsuite-add-a-test-for-tc-action-error-messages.patch 0003-testsuite-add-tc-filter-pref-and-handle-tests.patch 
