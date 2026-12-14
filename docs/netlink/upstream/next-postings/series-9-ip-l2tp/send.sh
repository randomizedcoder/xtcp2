#!/bin/sh
# [PATCH iproute2-next 0/4] ip l2tp: show, add and del corrections
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-l2tp-do-not-show-the-previous-session-s-cookie.patch 0002-ip-l2tp-stop-when-the-tunnel-cannot-be-added.patch 0003-ip-l2tp-refuse-a-session_id-with-del-tunnel.patch 0004-testsuite-add-ip-l2tp-tests.patch 
