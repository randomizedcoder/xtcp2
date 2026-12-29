#!/bin/sh
# [RFC PATCH iproute2 0/2] tc: ematch: quoted strings
# Draft of 2026-12-17, applies on iproute2 main fee3e27e. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-tc-ematch-enlarge-the-string-buffer-by-the-length-th.patch 0002-tc-ematch-give-each-quoted-string-its-own-buffer.patch
