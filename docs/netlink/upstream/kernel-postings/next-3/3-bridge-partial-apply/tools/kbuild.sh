#!/bin/sh
# build patched then stock bzImages; all compiler warnings for net/bridge are kept
set -e
S=$S
cd $S/k25
PATCHED=$(git rev-parse HEAD)
BASE=0439aad66eaa
. $S/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
set -e
make O='$S'/kout olddefconfig >/dev/null
echo "--- building patched"
make O='$S'/kout -j22 bzImage > '$S'/build-patched.log 2>&1
cp '$S'/kout/arch/x86/boot/bzImage '$S'/kimg/bz-patched
echo "--- W=1 net/bridge (patched)"
touch net/bridge/br_netlink.c net/bridge/br_if.c net/bridge/br_stp_if.c
make O='$S'/kout W=1 -j22 net/bridge/ > '$S'/build-bridge-w1.log 2>&1
echo "--- building stock"
git checkout -q --detach '$BASE'
make O='$S'/kout -j22 bzImage > '$S'/build-stock.log 2>&1
cp '$S'/kout/arch/x86/boot/bzImage '$S'/kimg/bz-stock
git checkout -q k25-brport-validate
echo done
'
