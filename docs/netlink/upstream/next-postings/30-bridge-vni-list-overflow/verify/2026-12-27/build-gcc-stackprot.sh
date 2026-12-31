#!/bin/sh
# build-gcc.sh DIR : nixpkgs gcc with its default hardening, iproute2's default -O2; conf dir is the tree's etc/iproute2
set -eu
PATH=/nix/store/7gmwi845j9w2a9vml9v8fcmldcjh7vdx-bison-3.8.2/bin:/nix/store/0v45b06l886mlbbw54y5pxgq1nh6pj6p-flex-2.6.4/bin:$PATH
export LDLIBS='-L/nix/store/g5r5v78yig5lf2srpcm1dwcnzs2g522v-libbpf-1.8.0/lib -lbpf'
cd "$1"
make clean >/dev/null 2>&1 || true
cp /tmp/ipr-fix/config.mk .
make -j16 CC=gcc SUBDIRS="lib ip bridge" CONF_USR_DIR="$1/etc/iproute2" EXTRA_CFLAGS="-D_FORTIFY_SOURCE=2 -fstack-protector-strong"
