#!/bin/sh
# [RFC PATCH iproute2-next] bridge: vni: refuse a vni list that does not fit in the message
# Draft of 2026-12-27, applies on iproute2-next f12e5bf3 (on top of 80a1553e). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-bridge-vni-refuse-a-vni-list-that-does-not-fit-in-th.patch
