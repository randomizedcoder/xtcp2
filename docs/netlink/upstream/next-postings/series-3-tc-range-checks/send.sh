#!/bin/sh
# [PATCH iproute2-next 0/2] tc: tbf burst above 4 GiB, red probability 1
# Prepared 2026-12-13, applies on iproute2-next 69369c5c. NOT SENT.
#
# This script only does a dry run: it prints the mails and recipients and
# contacts no server. Recipients come from the To:/Cc: headers in the files.
# To send, after Dave approves, run the same command by hand without
# --dry-run, from this folder.
set -eu
cd "$(dirname "$0")"
git send-email --dry-run --suppress-cc=self --no-signed-off-by-cc \
	0000-cover-letter.patch 0001-tc-tbf-compute-the-burst-time-from-the-64-bit-rate.patch 0002-tc-red-send-max_P-0xffffffff-for-a-probability-of-1.patch 
