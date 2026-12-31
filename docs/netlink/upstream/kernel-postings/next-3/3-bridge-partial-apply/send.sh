#!/bin/sh
# [RFC PATCH net-next] net: bridge: check port cost, priority and group_fwd_mask in the policy
# RFC draft of 2026-12-17, rebased 2026-12-28 on net-next 52ea7895c537. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Sending is a separate decision for Dave; nothing here sends.
set -eu
cd "$(dirname "$0")"/patches
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-net-bridge-check-port-cost-priority-and-group_fwd_ma.patch
