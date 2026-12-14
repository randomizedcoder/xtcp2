#!/bin/sh
# [PATCH iproute2-next 0/4] refuse four kinds of input that are accepted today
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-l2tp-refuse-a-session_id-with-del-tunnel.patch 0002-ip-macsec-refuse-an-address-with-no-port.patch 0003-bridge-check-the-VLAN-ID-given-to-the-show-filters.patch 0004-tc-refuse-a-handle-that-is-not-a-number-for-basic-cg.patch 
