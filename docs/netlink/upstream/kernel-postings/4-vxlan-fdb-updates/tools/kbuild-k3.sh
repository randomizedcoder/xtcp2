#!/bin/sh
# kbuild-k3.sh WORKTREE BASE TAG: build patched (worktree HEAD) then stock (BASE)
# bzImages into kimg/bz-TAG-{patched,stock}; warnings kept, W=1 on drivers/net/vxlan
set -e
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
WT=$1; BASE=$2; TAG=$3; O=$S/kout-$TAG
cd $WT
BR=$(git rev-parse --abbrev-ref HEAD)
. $S/hostflags.env
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')"
export LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
export S WT BASE TAG O BR
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#perl nixpkgs#cpio nixpkgs#zlib nixpkgs#elfutils nixpkgs#openssl --command sh -c '
set -e
mkdir -p $O $S/kimg
if [ ! -f $O/.config ]; then
	cp $S/kout/.config $O/.config
	printf "CONFIG_VXLAN=y\nCONFIG_VETH=y\nCONFIG_NET_VRF=y\nCONFIG_NET_L3_MASTER_DEV=y\nCONFIG_MPLS=y\nCONFIG_MPLS_ROUTING=y\nCONFIG_MPLS_IPTUNNEL=y\nCONFIG_LWTUNNEL=y\nCONFIG_IPV6_MULTIPLE_TABLES=y\nCONFIG_L2TP=y\nCONFIG_L2TP_V3=y\nCONFIG_L2TP_IP=y\nCONFIG_L2TP_ETH=y\nCONFIG_PPPOL2TP=y\nCONFIG_PPP=y\n" > $O/frag
	scripts/kconfig/merge_config.sh -m -O $O $O/.config $O/frag >/dev/null 2>&1
fi
make O=$O olddefconfig >/dev/null
echo "--- building patched $TAG"
make O=$O -j22 bzImage > $S/build-$TAG-patched.log 2>&1
cp $O/arch/x86/boot/bzImage $S/kimg/bz-$TAG-patched
touch drivers/net/vxlan/vxlan_core.c
make O=$O W=1 -j22 drivers/net/vxlan/ > $S/build-$TAG-w1.log 2>&1
echo "--- building stock $TAG"
git checkout -q --detach $BASE
make O=$O -j22 bzImage > $S/build-$TAG-stock.log 2>&1 || { git checkout -q $BR; exit 1; }
cp $O/arch/x86/boot/bzImage $S/kimg/bz-$TAG-stock
git checkout -q $BR
echo done $TAG
'
