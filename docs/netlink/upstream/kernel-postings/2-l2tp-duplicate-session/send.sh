#!/bin/sh
# [PATCH net 0/2] l2tp: refuse a duplicate session ID in the same UDP tunnel
# Reworked 2026-12-16, applies on net 11c49aab6956. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-l2tp-refuse-a-duplicate-session-ID-in-the-same-UDP-t.patch 0002-selftests-net-add-an-l2tp-session-ID-test.patch 
