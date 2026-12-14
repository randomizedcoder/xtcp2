#!/bin/sh
# [PATCH iproute2-next 0/3] ip xfrm: GRE key filter and output-mark 0
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-xfrm-match-the-whole-GRE-key-in-policy-list-and-d.patch 0002-ip-xfrm-send-an-output-mark-of-0-when-it-has-a-mask.patch 0003-testsuite-add-ip-xfrm-GRE-key-filter-and-output-mark.patch 
