#!/bin/sh
# [RFC PATCH iproute2] bridge: vni: refuse a vni list that does not fit in the message
# Draft of 2026-12-17, applies on iproute2 main fee3e27e. NOT SENT.
# HELD: Stephen's "bridge: vni: validate VNI arguments" (07/17) changes the same
# function; rebase onto it after it lands.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-bridge-vni-refuse-a-vni-list-that-does-not-fit-in-th.patch
