#!/bin/sh
# [PATCH iproute2-next 0/3] ip ila, ip fou: stop after a parse error
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-ila-do-not-send-the-request-after-a-parse-error.patch 0002-ip-fou-do-not-send-the-request-after-a-parse-error.patch 0003-testsuite-add-ip-ila-and-ip-fou-parse-error-tests.patch 
