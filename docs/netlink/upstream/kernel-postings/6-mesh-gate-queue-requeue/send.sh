#!/bin/sh
# [RFC PATCH wireless-next] wifi: mac80211: mesh: keep frames that could not be moved to a gate
# Draft of 2026-12-23, applies on wireless-next 73726e7bf8e6.
# SENT 2026-12-23 15:29 PST with a separate git send-email run that Dave
# approved; do not resend.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-wifi-mac80211-mesh-keep-frames-that-could-not-be-mov.patch
