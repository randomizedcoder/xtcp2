#!/bin/sh
# [PATCH 0/1] NFSv4: fix an uninitialized free and a fattr leak in nfs4_try_migration()
# Draft of 2026-12-19, applies on the pin (torvalds v7.4-rc4 b6a9fa34). NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-NFSv4-Fix-an-uninitialized-free-and-a-fattr-leak-in-.patch
