#!/bin/sh
# [PATCH iproute2-next 0/4] ip: macsec: address, port and replay window
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-macsec-refuse-an-address-with-no-port.patch 0002-ip-macsec-show-the-replay-window-as-unsigned.patch 0003-ip-macsec-accept-a-replay-window-of-4294967295.patch 0004-testsuite-add-an-ip-link-add-type-macsec-test.patch 
