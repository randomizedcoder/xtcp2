#!/bin/sh
# kbuild3.sh : add veth/ESP to the config, build patched (fix commit ba019e1f7b6b applied) then stock
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
cd $S/k-l2tp || exit 1
I=""; L=""
for p in elfutils openssl zlib; do
  I="$I -I$(nix eval --raw nixpkgs#$p.dev)/include"; L="$L -L$(nix eval --raw nixpkgs#$p.out)/lib"
done
export HOSTCFLAGS="$I" HOSTLDFLAGS="$L"
export C_INCLUDE_PATH="$(echo $I | sed 's/-I//g; s/ /:/g')" LIBRARY_PATH="$(echo $L | sed 's/-L//g; s/ /:/g')"
nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#flex nixpkgs#bison nixpkgs#bc nixpkgs#elfutils.dev nixpkgs#elfutils nixpkgs#openssl.dev nixpkgs#openssl nixpkgs#perl nixpkgs#pkg-config nixpkgs#python3 nixpkgs#kmod nixpkgs#cpio nixpkgs#zlib.dev nixpkgs#zlib -c sh -c '
S='$S'
./scripts/config --file $S/k-out/.config -e VETH -e INET_ESP -e INET6_ESP -e XFRM_USER -e CRYPTO_AES -e CRYPTO_CBC -e CRYPTO_GCM -e CRYPTO_SHA1 -e CRYPTO_SHA256 -e CRYPTO_HMAC -e CRYPTO_AEAD -e CRYPTO_ECHAINIV -e CRYPTO_SEQIV
make -s O=$S/k-out olddefconfig || exit 1
make -s O=$S/k-out -j22 bzImage 2>&1 | grep -E "error|Error|warning: .*l2tp"
cp $S/k-out/arch/x86/boot/bzImage $S/bz-patched3 && echo built-patched || exit 1
git show ba019e1f7b6b -- net/l2tp | git apply -R || exit 1
make -s O=$S/k-out -j22 bzImage 2>&1 | grep -E "error|Error"
cp $S/k-out/arch/x86/boot/bzImage $S/bz-stock3 && echo built-stock
git checkout -q ba019e1f7b6b -- net/l2tp
'
grep -E '^CONFIG_(VETH|INET_ESP|INET6_ESP|CRYPTO_GCM|L2TP_ETH)=' $S/k-out/.config
