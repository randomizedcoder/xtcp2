#!/bin/sh
# [PATCH net-next] selftests: netdevsim: write the maximum resource size as a number
# Draft of 2026-12-29, applies on net-next 52ea7895c537. NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the file.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-selftests-netdevsim-write-the-maximum-resource-size-.patch
