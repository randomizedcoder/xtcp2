#!/bin/sh
# [RFC PATCH iproute2 0/4] tc: flower: MAC address and enc option parsing
# Draft of 2026-12-17, applies on iproute2 main fee3e27e. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-tc-flower-refuse-a-MAC-address-that-is-not-six-bytes.patch 0002-tc-flower-refuse-a-MAC-address-prefix-longer-than-48.patch 0003-tc-flower-count-the-bytes-the-enc-option-parsers-cop.patch 0004-tc-flower-do-not-read-a-gtp-option-field-that-is-not.patch
