#!/bin/sh
# [PATCH iproute2-next 0/4] testsuite: tests for the four stricter input checks
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-testsuite-ip-l2tp-add-del-tunnel-rows-with-a-session.patch 0002-testsuite-ip-link-macsec-add-rows-for-an-address-wit.patch 0003-testsuite-add-a-bridge-show-VLAN-ID-filter-test.patch 0004-testsuite-add-a-tc-filter-handle-test.patch 
