#!/bin/sh
# [RFC PATCH iproute2 0/6] tc, ip: MAC address and flower enc option parsing
# Draft of 2026-12-28, applies on iproute2 main dd6815bf (v7.4.0). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-tc-flower-refuse-a-MAC-address-that-is-not-six-bytes.patch \
	0002-tc-vlan-refuse-a-MAC-address-that-is-not-six-bytes.patch \
	0003-ip-macsec-refuse-an-address-that-is-not-six-bytes.patch \
	0004-tc-flower-refuse-a-MAC-address-prefix-longer-than-48.patch \
	0005-tc-flower-refuse-erspan_opts-that-has-no-or-does-not.patch \
	0006-tc-flower-do-not-read-a-gtp-option-field-that-is-not.patch
