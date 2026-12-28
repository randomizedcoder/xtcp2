#!/bin/sh
# [PATCH iproute2] ip xfrm: monitor: hide the keys of SA events with nokeys
# Prepared 2026-12-27, applies on iproute2 main dd6815bf (v7.4.0). NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-ip-xfrm-monitor-hide-the-keys-of-SA-events-with-noke.patch
