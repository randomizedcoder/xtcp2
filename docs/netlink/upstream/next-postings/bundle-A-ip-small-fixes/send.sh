#!/bin/sh
# [PATCH iproute2-next 00/15] ip: small fixes
# SENT 2026-12-13 15:05 PST to netdev (log: verify/sent.txt). Tests series not sent yet.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-ip-seg6-reject-an-invalid-hmac-key-id.patch 0002-ip-vti-keep-the-tunnel-s-device-on-change.patch 0003-ip-link-return-the-afstats-error.patch 0004-ip-sr-refuse-an-hmac-secret-longer-than-64-bytes.patch 0005-ip-sr-show-all-of-a-64-byte-hmac-secret.patch 0006-ip-ila-do-not-send-the-request-after-a-parse-error.patch 0007-ip-fou-do-not-send-the-request-after-a-parse-error.patch 0008-ip-xfrm-match-the-whole-GRE-key-in-policy-list-and-d.patch 0009-ip-xfrm-send-an-output-mark-of-0-when-it-has-a-mask.patch 0010-ip-l2tp-do-not-show-the-previous-session-s-cookie.patch 0011-ip-l2tp-stop-when-the-tunnel-cannot-be-added.patch 0012-ip-macsec-show-the-replay-window-as-unsigned.patch 0013-ip-macsec-accept-a-replay-window-of-4294967295.patch 0014-ip-l2tp-refuse-a-session_id-with-del-tunnel.patch 0015-ip-macsec-refuse-an-address-with-no-port.patch 
