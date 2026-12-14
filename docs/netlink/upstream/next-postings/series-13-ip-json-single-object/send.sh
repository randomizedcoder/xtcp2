#!/bin/sh
# [PATCH iproute2-next 0/4] ip: print JSON for show of one vrf, tcp_metrics or netconf entry
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-vrf-print-JSON-for-show-with-a-name.patch 0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch 0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch 0004-testsuite-add-j-show-tests-for-vrf-netconf-and-tcp_m.patch 
