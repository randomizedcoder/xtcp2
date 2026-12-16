#!/bin/sh
# [PATCH iproute2 0/4] tc: flower parse fixes
# Prepared 2026-12-16, applies on iproute2 main ee771593. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-tc-flower-refuse-a-MAC-address-that-is-not-six-bytes.patch \
	0002-tc-flower-bound-the-MAC-address-mask-prefix-length.patch \
	0003-tc-flower-bound-the-enc-option-parsers-by-their-buff.patch \
	0004-tc-flower-guard-the-gtp-option-token-against-a-missi.patch
