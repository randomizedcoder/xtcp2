#!/bin/sh
# [PATCH iproute2 0/7] testsuite: tests for the ip small fixes
# Prepared 2026-12-13, applies on iproute2 main ee771593 (retargeted 2026-12-15). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-testsuite-add-an-ip-link-change-type-vti-test.patch 0002-testsuite-add-an-ip-link-afstats-exit-status-test.patch 0003-testsuite-add-an-ip-sr-hmac-secret-length-test.patch 0004-testsuite-add-ip-ila-and-ip-fou-parse-error-tests.patch 0005-testsuite-add-ip-xfrm-GRE-key-filter-and-output-mark.patch 0006-testsuite-add-ip-l2tp-tests.patch 0007-testsuite-add-an-ip-link-add-type-macsec-test.patch 
