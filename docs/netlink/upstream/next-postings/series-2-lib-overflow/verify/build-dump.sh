#!/bin/sh
# va-dump.sh TREE OUTBIN : build verify/dump.c against a sanitizer-built tree
V=/home/das/Downloads/xtcp2/docs/netlink/upstream/next-postings/series-2-lib-overflow/verify
cd "$1" || exit 1
nix shell nixpkgs#gcc -c gcc -fsanitize=undefined,float-cast-overflow -Iinclude -Iinclude/uapi $V/dump.c lib/libutil.a lib/libnetlink.a -L/nix/store/jrv8c12l249m8xacb6vbgsbjzjk1z79h-libmnl-1.0.5/lib -lmnl -lm -o "$2"
