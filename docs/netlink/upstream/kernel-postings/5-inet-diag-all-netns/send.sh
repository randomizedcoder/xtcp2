#!/bin/sh
# [RFC PATCH net-next 0/6] sock_diag: host-wide TCP socket dumps
# RFC of 2026-12-22, applies on net-next 73726e7bf8e6. SENT to netdev 2026-12-22.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# Kept as a record; do not send these files again.
set -eu
cd "$(dirname "$0")"/rfc-net-next
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch \
	0001-net-add-get_net_ns_after-to-walk-namespaces-in-cooki.patch \
	0002-tcp_diag-factor-the-hash-table-walk-into-tcp_diag_du.patch \
	0003-inet_diag-add-INET_DIAG_NETNS_COOKIE.patch \
	0004-sock_diag-add-opt-in-host-wide-TCP-dumps.patch \
	0005-net-add-a-host-sysctl-for-host-wide-socket-diagnosti.patch \
	0006-selftests-net-test-host-wide-TCP-socket-dumps.patch
