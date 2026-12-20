#!/bin/sh
# kbuild-frr.sh: two prototype kernels on net 3a45af2378af, same config as bz-v5-*:
#   bz-v5-rejdiff: reject a src_vni that differs from the device VNI (option b)
#   bz-v5-rejall:  reject any src_vni on a device without external mode
# Prototypes for testing only. The worktree is restored afterwards.
set -e
S=${S:?set S to the scratch directory}
O=$S/kout-v5
cd $S/kv2
. $S/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
export S O
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl nixpkgs#python3 --command sh -c '
set -e
git checkout -q --detach 3a45af2378af
for tag in rejdiff rejall; do
	git checkout -q -- drivers/net/vxlan/vxlan_core.c
	python3 -I $S/frr-test/proto.py $tag drivers/net/vxlan/vxlan_core.c
	git diff > $S/frr-test/proto-$tag.diff
	echo "--- building $tag"
	make O=$O -j22 bzImage > $S/frr-test/build-$tag.log 2>&1
	cp $O/arch/x86/boot/bzImage $S/kimg/bz-v5-$tag
	echo "warnings: $(grep -c "warning:" $S/frr-test/build-$tag.log || true)"
done
git checkout -q -- drivers/net/vxlan/vxlan_core.c
git status --short | head -3
echo done
'
