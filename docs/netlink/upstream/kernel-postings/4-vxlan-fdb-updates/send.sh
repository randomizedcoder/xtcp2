#!/bin/sh
# [RFC PATCH net 0/2] vxlan: FDB entries with a different source VNI
# RFC draft of 2026-12-19, applies on net 3a45af2378af. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"/net
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-vxlan-use-the-device-VNI-for-an-FDB-entry-added-with.patch \
	0002-selftests-net-vxlan-test-src_vni-without-external-mo.patch
