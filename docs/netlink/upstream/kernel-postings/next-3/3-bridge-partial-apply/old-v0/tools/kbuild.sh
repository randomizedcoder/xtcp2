#!/bin/sh
# kbuild.sh: build patched then stock bzImages for the K25 selftest.
# All local: worktree /tmp/jw/k25 is on the patched HEAD (net tip
# 548a0565220f + git am of 0001+0002); the stock build checks out the
# same base detached, then returns.
set -e
cd /tmp/jw/k25
PATCHED=$(git rev-parse HEAD)
BASE=548a0565220f
. /tmp/jw/k25s/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"

nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
set -e
cd /tmp/jw/k25
if [ ! -f /tmp/jw/kout-net/.config ]; then
	make O=/tmp/jw/kout-net defconfig >/dev/null
	make O=/tmp/jw/kout-net kvm_guest.config >/dev/null
	make O=/tmp/jw/kout-net olddefconfig >/dev/null
fi
printf "CONFIG_BRIDGE=y\nCONFIG_BRIDGE_IGMP_SNOOPING=y\nCONFIG_DUMMY=y\nCONFIG_NET_NS=y\nCONFIG_USER_NS=y\n" > /tmp/jw/k25s/k25.frag
scripts/kconfig/merge_config.sh -m -O /tmp/jw/kout-net /tmp/jw/kout-net/.config /tmp/jw/k25s/k25.frag >/dev/null 2>&1
make O=/tmp/jw/kout-net olddefconfig >/dev/null
echo "--- building patched '"$PATCHED"'"
make O=/tmp/jw/kout-net -j20 bzImage 2>&1 | grep -iE "(^|[ :])(error|Error)" | head -10
cp /tmp/jw/kout-net/arch/x86/boot/bzImage /tmp/jw/k25s/bz-patched
echo "--- building stock '"$BASE"'"
git checkout -q --detach '"$BASE"'
make O=/tmp/jw/kout-net -j20 bzImage 2>&1 | grep -iE "(^|[ :])(error|Error)" | head -10
cp /tmp/jw/kout-net/arch/x86/boot/bzImage /tmp/jw/k25s/bz-stock
git checkout -q '"$PATCHED"'
echo done
'
ls -la /tmp/jw/k25s/bz-patched /tmp/jw/k25s/bz-stock
