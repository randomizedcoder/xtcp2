#!/bin/sh
# [RFC PATCH iproute2 0/2] bridge: stop "help" from dropping the next word
# Draft of 2026-12-29, applies on iproute2 main dd6815bf (and next f12e5bf3). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-bridge-fdb-print-usage-on-help-in-flush.patch \
	0002-bridge-vlan-print-usage-on-help.patch
