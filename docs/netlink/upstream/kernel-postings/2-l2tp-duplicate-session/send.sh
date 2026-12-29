#!/bin/sh
# [RFC PATCH net 0/2] l2tp: a duplicate session ID in one UDP tunnel
# RFC draft of 2026-12-17, rebased 2026-12-28 on net a786e9f71866. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-l2tp-refuse-a-duplicate-session-ID-in-the-same-UDP-t.patch 0002-selftests-net-add-an-l2tp-session-ID-test.patch
