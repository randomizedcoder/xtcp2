#!/bin/sh
# [PATCH iproute2-next] tc: ematch: enlarge the string buffer by the length
# that is appended
# Draft of 2026-12-28, applies on iproute2-next f12e5bf3. NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Sending is a separate decision for Dave; nothing here
# sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-tc-ematch-enlarge-the-string-buffer-by-the-length-th.patch
