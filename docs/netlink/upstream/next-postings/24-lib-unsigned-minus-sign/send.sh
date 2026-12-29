#!/bin/sh
# [RFC PATCH iproute2-next] lib: refuse a minus sign in the unsigned number parsers
# Draft of 2026-12-29, applies on iproute2-next f12e5bf3 (and main dd6815bf). NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-lib-refuse-a-minus-sign-in-the-unsigned-number-parse.patch
