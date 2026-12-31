#!/bin/sh
# [RFC PATCH iproute2] tc: ematch: give each quoted string its own buffer
# Draft of 2026-12-28, applies on iproute2 main dd6815bf. NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-tc-ematch-give-each-quoted-string-its-own-buffer.patch
