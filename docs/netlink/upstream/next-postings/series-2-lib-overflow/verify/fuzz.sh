#!/bin/sh
# va-fuzz.sh TREE SECONDS : build lib/ for libFuzzer and run verify/fuzz.c
V=/home/das/Downloads/xtcp2/docs/netlink/upstream/next-postings/series-2-lib-overflow/verify
SECS=$2
cd "$1" || exit 1
mkdir -p corpus
for s in 1mbit 5ms 10k 1.5s nan inf 4294967296 1e30 18446744073709551616 300; do printf %s "$s" > corpus/$s; done
printf '"bit"\n"kbit"\n"mbit"\n"gbit"\n"tbit"\n"bps"\n"s"\n"ms"\n"us"\n"ns"\n"sec"\n"k"\n"kb"\n"m"\n"g"\n"nan"\n"inf"\n"e"\n"."\n"0x"\n"p"\n' > dict.txt
PKG_CONFIG_PATH=/nix/store/k213swd7crjmz075h4pzrgglsf57bpji-libmnl-1.0.5-dev/lib/pkgconfig nix shell nixpkgs#clang nixpkgs#gnumake nixpkgs#pkg-config nixpkgs#bison nixpkgs#flex nixpkgs#libmnl nixpkgs#libmnl.dev -c sh -c '
[ -f config.mk ] || CC=clang ./configure >/dev/null 2>&1
SAN="-O1 -g -fsanitize=address,undefined,float-cast-overflow -fno-sanitize-recover=undefined"
make -j16 SUBDIRS=lib CC=clang CCOPTS="$SAN -fsanitize=fuzzer-no-link" 2>&1 | grep -E "error:"
clang $SAN -fsanitize=fuzzer -Iinclude -Iinclude/uapi '$V'/fuzz.c lib/libutil.a lib/libnetlink.a -L/nix/store/jrv8c12l249m8xacb6vbgsbjzjk1z79h-libmnl-1.0.5/lib -lmnl -lm -o fuzz || exit 1
./fuzz -max_total_time='$SECS' -max_len=64 -dict=dict.txt -only_ascii=1 corpus > fuzz.log 2>&1; echo "fuzz rc=$?"'
grep -E 'runtime error|SUMMARY|^Done|ERROR: libFuzzer' fuzz.log | cut -c1-220 | head -5
