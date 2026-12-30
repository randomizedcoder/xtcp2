#!/bin/sh
# [RFC PATCH iproute2] bridge: vlan: print usage on help
# Draft of 2026-12-29, applies on iproute2 main dd6815bf (and next f12e5bf3). NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-bridge-vlan-print-usage-on-help.patch
