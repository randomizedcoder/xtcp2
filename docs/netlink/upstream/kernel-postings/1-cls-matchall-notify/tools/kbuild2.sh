#!/bin/sh
# kbuild2.sh : in k-rev (net tip + 3 patches), build patched then stock with the tdc config (=y)
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad
cd $S/k-rev || exit 1
PATCHED=$(git rev-parse HEAD)
mkdir -p $S/k-out2 $S/tdc
cp -r tools/testing/selftests/tc-testing/. $S/tdc/
[ -f $S/k-out2/.config ] || cp $S/k-out/.config $S/k-out2/.config
grep -E '^CONFIG_' tools/testing/selftests/tc-testing/config | sed 's/=m$/=y/' > $S/tdc.frag
echo CONFIG_DEBUG_FS=y >> $S/tdc.frag
I=""; L=""
for p in elfutils openssl zlib; do
  I="$I -I$(nix eval --raw nixpkgs#$p.dev)/include"; L="$L -L$(nix eval --raw nixpkgs#$p.out)/lib"
done
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')" LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#elfutils nixpkgs#openssl nixpkgs#perl nixpkgs#python3 nixpkgs#kmod nixpkgs#cpio nixpkgs#zlib -c sh -c '
S='$S'
./scripts/kconfig/merge_config.sh -m -O $S/k-out2 $S/k-out2/.config $S/tdc.frag >/dev/null 2>&1
make -s O=$S/k-out2 olddefconfig || exit 1
make -s O=$S/k-out2 -j20 bzImage 2>&1 | grep -E "error|Error"
cp $S/k-out2/arch/x86/boot/bzImage $S/bz2-patched && echo built-patched
git checkout -q --detach 28a371228d4e || exit 1
make -s O=$S/k-out2 -j20 bzImage 2>&1 | grep -E "error|Error"
cp $S/k-out2/arch/x86/boot/bzImage $S/bz2-stock && echo built-stock
git checkout -q --detach '$PATCHED'
'
ls -la $S/bz2-*; grep -E '^CONFIG_(VETH|IFB|NETDEVSIM|NET_CLS_CGROUP|NET_CLS_MATCHALL|NET_ACT_MIRRED|NET_EMATCH_CMP)=' $S/k-out2/.config
