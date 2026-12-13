#!/bin/sh
# va-build.sh TREE : full gcc build under bear with conversion warnings; log in TREE/va-gcc.log
cd "$1" || exit 1
export XC="-O2 -g -Wfloat-conversion -Wmaybe-uninitialized -Wuninitialized"
PKG_CONFIG_PATH=/nix/store/k213swd7crjmz075h4pzrgglsf57bpji-libmnl-1.0.5-dev/lib/pkgconfig nix shell nixpkgs#gcc nixpkgs#gnumake nixpkgs#pkg-config nixpkgs#bison nixpkgs#flex nixpkgs#libmnl nixpkgs#libmnl.dev nixpkgs#bear -c sh -c '
[ -f config.mk ] || ./configure >/dev/null 2>&1
bear -- make -j16 CCOPTS="$XC" LDFLAGS="-Wl,-export-dynamic" > va-gcc.log 2>&1; echo "make rc=$?"'
grep -c "warning:" va-gcc.log; ls -la compile_commands.json | cut -c20-
