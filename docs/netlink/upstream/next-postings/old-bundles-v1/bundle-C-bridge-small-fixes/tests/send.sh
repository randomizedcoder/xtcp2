#!/bin/sh
# [PATCH iproute2-next 0/2] testsuite: tests for bridge mst show and vlan tunnelshow -s
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-testsuite-add-a-bridge-mst-show-test.patch 0002-testsuite-add-a-bridge-vlan-tunnelshow-s-test.patch 
