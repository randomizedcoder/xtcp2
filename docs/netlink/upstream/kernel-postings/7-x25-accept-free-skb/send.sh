#!/bin/sh
# [PATCH net-next] net/x25: free the skb on the no-socket exit in x25_accept()
# Draft of 2026-12-24, applies on net-next 52ea7895c537. NOT SENT: held until net-next reopens.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-net-x25-free-the-skb-on-the-no-socket-exit-in-x25_ac.patch
