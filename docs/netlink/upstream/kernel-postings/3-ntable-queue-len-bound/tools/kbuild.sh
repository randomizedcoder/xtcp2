#!/bin/sh
# rt5build.sh: build patched then stock bzImages for the RT5 selftest.
# All local: worktree /tmp/jw/rt5 is on the patched HEAD (net-next tip
# 933099928a74 + the two patches); the stock build checks out the same
# base detached, then returns.
set -e
cd /tmp/jw/rt5
PATCHED=$(git rev-parse HEAD)
BASE=933099928a74
. /tmp/jw/k25s/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"

nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
set -e
cd /tmp/jw/rt5
if [ ! -f /tmp/jw/rout-net/.config ]; then
	make O=/tmp/jw/rout-net defconfig >/dev/null
	make O=/tmp/jw/rout-net kvm_guest.config >/dev/null
	make O=/tmp/jw/rout-net olddefconfig >/dev/null
fi
printf "CONFIG_BRIDGE=y\nCONFIG_BRIDGE_IGMP_SNOOPING=y\nCONFIG_DUMMY=y\nCONFIG_NET_NS=y\nCONFIG_USER_NS=y\n" > /tmp/jw/rt5s/rt5.frag
scripts/kconfig/merge_config.sh -m -O /tmp/jw/rout-net /tmp/jw/rout-net/.config /tmp/jw/rt5s/rt5.frag >/dev/null 2>&1
make O=/tmp/jw/rout-net olddefconfig >/dev/null
echo "--- building patched '"$PATCHED"'"
make O=/tmp/jw/rout-net -j20 bzImage 2>&1 | grep -iE "(^|[ :])(error|Error)" | head -10
cp /tmp/jw/rout-net/arch/x86/boot/bzImage /tmp/jw/rt5s/bz-patched
echo "--- building stock '"$BASE"'"
git checkout -q --detach '"$BASE"'
make O=/tmp/jw/rout-net -j20 bzImage 2>&1 | grep -iE "(^|[ :])(error|Error)" | head -10
cp /tmp/jw/rout-net/arch/x86/boot/bzImage /tmp/jw/rt5s/bz-stock
git checkout -q '"$PATCHED"'
echo done
'
ls -la /tmp/jw/rt5s/bz-patched /tmp/jw/rt5s/bz-stock
