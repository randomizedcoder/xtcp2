#!/bin/sh
# [PATCH iproute2] lib: fix a double fclose() in read_prop()
# Prepared 2026-12-14, applies on iproute2 main a6af1156 (and next
# 69369c5c: read_prop is identical in both). NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients
# and contacts no server. Recipients come from the To:/Cc: headers in
# the patch. To send, after review, run the same command by hand
# without --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-lib-fix-a-double-fclose-in-read_prop.patch
