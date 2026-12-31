#!/bin/sh
# [PATCH iproute2 0/2] bridge: fix two show commands
# Prepared 2026-12-27, reworded later the same day, applies on iproute2 main dd6815bf (v7.4.0). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-bridge-mst-skip-ports-without-MST-state.patch \
	0002-bridge-vlan-preserve-tunnelshow-output-with-s.patch
