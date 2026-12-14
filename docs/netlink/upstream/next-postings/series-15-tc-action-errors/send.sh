#!/bin/sh
# [PATCH iproute2-next 0/3] tc: actions: two error message corrections
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-tc-actions-stop-after-a-failed-get-or-delete.patch 0002-tc-police-say-why-rate-with-avrate-is-refused.patch 0003-testsuite-add-a-test-for-tc-action-error-messages.patch 
