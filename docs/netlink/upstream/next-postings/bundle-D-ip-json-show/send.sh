#!/bin/sh
# [PATCH iproute2 0/4] ip: print JSON for show of one vrf, tcp_metrics, netconf or tunnel entry
# Prepared 2026-12-28, applies on iproute2 main dd6815bf (v7.4.0). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-ip-vrf-print-JSON-for-show-with-a-name.patch \
	0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch \
	0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch \
	0004-ip-tunnel-print-JSON-for-show-with-a-name.patch
