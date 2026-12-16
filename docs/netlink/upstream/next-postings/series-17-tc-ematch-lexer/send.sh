#!/bin/sh
# [PATCH iproute2 0/3] tc: ematch lexer fixes
# Prepared 2026-12-15, applies on iproute2 main ee771593. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-tc-ematch-bound-the-run-append-by-the-run-length.patch \
	0002-tc-ematch-give-each-quoted-token-its-own-buffer.patch \
	0003-tc-ematch-undo-the-look-ahead-only-when-one-was-read.patch
