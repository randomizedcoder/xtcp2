#!/bin/sh
# kbuild-v5.sh STOCKREF PATCHEDREF: net stock and patched with KASAN, lockdep,
# the selftests' net and forwarding config (built in) and mlx5.
# Images: kimg/bz-v5-stock, kimg/bz-v5-vx
set -e
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
O=$S/kout-v5
cd $S/kv2
. $S/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
export S O STOCK=$1 PATCHED=$2
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
set -e
mkdir -p $O
git checkout -q --detach $STOCK
cp $S/kout-dbg/.config $O/.config
cat tools/testing/selftests/net/config tools/testing/selftests/net/forwarding/config | sed "s/=m$/=y/" > $O/frag
printf "CONFIG_VLAN_8021Q=y\nCONFIG_BRIDGE_VLAN_FILTERING=y\nCONFIG_BRIDGE_IGMP_SNOOPING=y\nCONFIG_MLXFW=y\nCONFIG_MLX5_CORE=y\nCONFIG_MLX5_CORE_EN=y\nCONFIG_KASAN=y\nCONFIG_PROVE_LOCKING=y\nCONFIG_DEBUG_ATOMIC_SLEEP=y\n# CONFIG_MODULE_SIG is not set\n" >> $O/frag
scripts/kconfig/merge_config.sh -m -O $O $O/.config $O/frag > $S/build-v5-merge.log 2>&1
make O=$O olddefconfig >/dev/null
grep -E "CONFIG_(KASAN|PROVE_LOCKING|BRIDGE_VLAN_FILTERING|VLAN_8021Q|MLX5_CORE|MLX5_CORE_EN|NET_9P_VIRTIO|VXLAN|NET_CLS_FLOWER|NET_ACT_MIRRED)=" $O/.config
for t in stock:$STOCK vx:$PATCHED; do
	tag=${t%%:*}; ref=${t#*:}
	git checkout -q --detach $ref
	echo "--- building $tag $(git rev-parse --short HEAD)"
	make O=$O -j22 bzImage > $S/build-v5-$tag.log 2>&1
	cp $O/arch/x86/boot/bzImage $S/kimg/bz-v5-$tag
	echo "warnings: $(grep -c "warning:" $S/build-v5-$tag.log || true)"
done
echo done
'
