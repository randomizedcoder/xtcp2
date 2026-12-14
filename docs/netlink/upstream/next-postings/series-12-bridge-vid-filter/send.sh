#!/bin/sh
# [PATCH iproute2-next 0/3] bridge: show filter VLAN ID and tunnelshow -s
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-bridge-check-the-VLAN-ID-given-to-the-show-filters.patch 0002-bridge-vlan-show-the-tunnels-for-tunnelshow-with-s.patch 0003-testsuite-add-bridge-show-filter-and-tunnelshow-s-te.patch 
