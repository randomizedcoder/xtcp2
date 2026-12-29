#!/bin/sh
# [PATCH iproute2-next] tc: flower: count the NUL in the enc option length checks
# Draft of 2026-12-28. Applies on top of the six-patch series in the parent
# folder, not on iproute2-next alone. NOT SENT.
#
# This script only does a dry run: it prints the mail and recipients and
# contacts no server. Sending is a separate decision for Dave; nothing here
# sends.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0001-tc-flower-count-the-NUL-in-the-enc-option-length-che.patch
