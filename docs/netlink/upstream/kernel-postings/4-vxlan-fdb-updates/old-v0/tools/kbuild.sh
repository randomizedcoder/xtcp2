#!/bin/sh
# kbuild.sh: build patched then stock bzImages for the K63/K69 selftest.
# All local: worktree /tmp/jw/kvx is on the patched HEAD (net tip
# b6a9fa34ce41 + the five patches); the stock build checks out the base
# detached, then returns.
set -e
cd /tmp/jw/kvx
PATCHED=$(git rev-parse HEAD)
BASE=b6a9fa34ce41
. /tmp/jw/kvxs/flags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"

nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
	set -e
	cd /tmp/jw/kvx
	if [ ! -f /tmp/jw/rout-net/.config ]; then
		make O=/tmp/jw/rout-net defconfig >/dev/null
		make O=/tmp/jw/rout-net kvm_guest.config >/dev/null
		make O=/tmp/jw/rout-net olddefconfig >/dev/null
	fi
	printf "CONFIG_VXLAN=y\n" > /tmp/jw/kvxs/k63.frag
	scripts/kconfig/merge_config.sh -m -O /tmp/jw/rout-net /tmp/jw/rout-net/.config /tmp/jw/kvxs/k63.frag >/dev/null 2>&1
	make O=/tmp/jw/rout-net olddefconfig >/dev/null
	echo "--- building patched '"$PATCHED"'"
	if ! make O=/tmp/jw/rout-net -j20 bzImage > /tmp/jw/kvxs/build-patched.log 2>&1; then
		echo "PATCHED BUILD FAILED"
		grep -iE "error|undefined reference" /tmp/jw/kvxs/build-patched.log | head -10
		exit 1
	fi
	cp /tmp/jw/rout-net/arch/x86/boot/bzImage /tmp/jw/kvxs/bz-patched
	echo "--- building stock '"$BASE"'"
	git checkout -q --detach '"$BASE"'
	if ! make O=/tmp/jw/rout-net -j20 bzImage > /tmp/jw/kvxs/build-stock.log 2>&1; then
		echo "STOCK BUILD FAILED"
		grep -iE "error|undefined reference" /tmp/jw/kvxs/build-stock.log | head -10
		git checkout -q '"$PATCHED"'
		exit 1
	fi
	cp /tmp/jw/rout-net/arch/x86/boot/bzImage /tmp/jw/kvxs/bz-stock
	git checkout -q '"$PATCHED"'
	echo done
'
ls -la /tmp/jw/kvxs/bz-patched /tmp/jw/kvxs/bz-stock
