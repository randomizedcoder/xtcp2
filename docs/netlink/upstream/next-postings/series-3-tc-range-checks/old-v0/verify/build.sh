# s3b.sh TREE plain|ubsan
cd "$1" || exit 1
if [ "$2" = ubsan ]; then XC="-O1 -g -fno-omit-frame-pointer -fsanitize=undefined,float-cast-overflow"; XL="-fsanitize=undefined,float-cast-overflow -Wl,-export-dynamic"; else XC="-O2 -g -Wfloat-conversion"; XL="-Wl,-export-dynamic"; fi
export XC XL
PKG_CONFIG_PATH=/nix/store/k213swd7crjmz075h4pzrgglsf57bpji-libmnl-1.0.5-dev/lib/pkgconfig nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#pkg-config nixpkgs#bison nixpkgs#flex nixpkgs#libmnl nixpkgs#libmnl.dev -c sh -c '
[ -f config.mk ] || ./configure >/dev/null 2>&1
make -j16 SUBDIRS="lib ip tc" CCOPTS="$XC" LDFLAGS="$XL" 2>&1 | grep -E "error:|warning:" | grep -E "q_tbf|q_red|q_gred|q_choke|q_sfq|tc_red|q_hfsc|error:"'
ls -la tc/tc ip/ip | cut -c20-
