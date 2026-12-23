#!/bin/sh
# [PATCH] NFSv4: Fix fattr cleanup on allocation failure in nfs4_try_migration()
# Draft of 2026-12-22, applies on the pin (torvalds v7.4-rc4 b6a9fa34).
# SENT 2026-12-22 15:40 PST with a separate git send-email run that Dave
# approved; do not resend.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-NFSv4-Fix-fattr-cleanup-on-allocation-failure-in-nfs.patch
