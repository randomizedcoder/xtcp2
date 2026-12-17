#!/bin/sh
# [PATCH iproute2] bridge: vni: stop at the message bound when building the vni list
# Prepared 2026-12-15, applies on iproute2 main ee771593. NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-bridge-vni-stop-at-the-message-bound-when-building-t.patch
