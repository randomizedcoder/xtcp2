#!/bin/sh
# kbuild.sh : build the patched then the stock bzImage from the k-l2tp worktree (net tip 08d0d57c8b4e)
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
cd $S/k-l2tp || exit 1
git diff > $S/l2tp.diff
I=""; L=""
for p in elfutils openssl zlib; do
  I="$I -I$(nix eval --raw nixpkgs#$p.dev)/include"; L="$L -L$(nix eval --raw nixpkgs#$p.out)/lib"
done
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')" LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#elfutils.dev nixpkgs#elfutils nixpkgs#openssl.dev nixpkgs#openssl nixpkgs#perl nixpkgs#pkg-config nixpkgs#python3 nixpkgs#kmod nixpkgs#cpio nixpkgs#zlib.dev nixpkgs#zlib -c sh -c '
S='$S'
if [ ! -f $S/k-out/.config ]; then
  make -s O=$S/k-out defconfig kvm_guest.config >/dev/null || exit 1
  ./scripts/config --file $S/k-out/.config -e NET_9P -e NET_9P_VIRTIO -e 9P_FS -e DUMMY -e DEVTMPFS -e DEVTMPFS_MOUNT -e USER_NS -e IPV6 -e L2TP -e L2TP_V3 -e L2TP_IP -e L2TP_ETH -e L2TP_DEBUGFS -e DEBUG_FS -e LWTUNNEL -e IPV6_ILA -e NET_FOU -e NET_FOU_IP_TUNNELS -e IPV6_SEG6_LWTUNNEL -e IPV6_SEG6_HMAC -e PROVE_LOCKING -e DEBUG_ATOMIC_SLEEP -e KASAN -d DEBUG_INFO_BTF -d WERROR
  make -s O=$S/k-out olddefconfig || exit 1
fi
make -s O=$S/k-out -j22 bzImage 2>&1 | grep -E "error|Error|warning: .*l2tp"
cp $S/k-out/arch/x86/boot/bzImage $S/bz-patched && echo built-patched || exit 1
git stash -q || exit 1
make -s O=$S/k-out -j22 bzImage 2>&1 | grep -E "error|Error"
cp $S/k-out/arch/x86/boot/bzImage $S/bz-stock && echo built-stock
git stash pop -q
'
grep -E '^CONFIG_(L2TP|L2TP_V3|L2TP_ETH|IPV6_ILA|NET_FOU|IPV6_SEG6_HMAC|KASAN|PROVE_LOCKING|DUMMY|9P_FS)=' $S/k-out/.config
ls -la $S/bz-*
