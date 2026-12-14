#!/bin/sh
# va-static.sh TREE OUT : static analysis of the touched files; needs TREE/compile_commands.json (bear)
T=$1; O=$2; mkdir -p "$O"; cd "$T" || exit 1
F="lib/utils.c lib/utils_math.c ip/iproute.c"
CHK='-*,bugprone-*,cert-*,clang-analyzer-*,misc-redundant-expression,-bugprone-easily-swappable-parameters,-bugprone-reserved-identifier,-bugprone-macro-parentheses,-bugprone-branch-clone,-bugprone-assignment-in-if-condition,-bugprone-multi-level-implicit-pointer-conversion,-cert-err33-c,-cert-dcl37-c,-cert-dcl51-cpp,-clang-analyzer-security.insecureAPI.DeprecatedOrUnsafeBufferHandling'
nix shell nixpkgs#clang-tools -c clang-tidy -p . --quiet -checks="$CHK" $F > "$O/clang-tidy.txt" 2>/dev/null
INC="-Iinclude -Iinclude/uapi -D_GNU_SOURCE -DHAVE_SETNS -DHAVE_HANDLE_AT -DCONF_USR_DIR=\"/usr/share/iproute2\" -DCONF_ETC_DIR=\"/etc/iproute2\" -DNETNS_RUN_DIR=\"/var/run/netns\" -DNETNS_ETC_DIR=\"/etc/netns\""
nix shell nixpkgs#cppcheck -c cppcheck --enable=warning,portability --inconclusive --library=posix --quiet -Iinclude -Iinclude/uapi -D_GNU_SOURCE --suppress=missingIncludeSystem --template='{file}:{line}: {severity}: {message} [{id}]' $F > "$O/cppcheck.txt" 2>&1
for f in $F; do
  nix shell nixpkgs#gcc -c sh -c "gcc $INC -O2 -fanalyzer -c $f -o /dev/null" 2>&1
done > "$O/gcc-analyzer.txt"
for f in $F; do
  nix shell nixpkgs#clang -c sh -c "clang $INC -O2 -fsyntax-only -Wno-everything -Wdangling -Wreturn-stack-address -Wconversion -Wfloat-conversion -Wimplicit-const-int-float-conversion -Wimplicit-int-float-conversion -Wsometimes-uninitialized -Wconditional-uninitialized -Xclang -fexperimental-lifetime-safety $f" 2>&1
  nix shell nixpkgs#clang -c sh -c "clang $INC --analyze -Xanalyzer -analyzer-output=text -Xanalyzer -analyzer-checker=core,unix,security,deadcode,nullability,optin.taint,alpha.core.BoolAssignment,alpha.core.Conversion,alpha.core.SizeofPtr,alpha.core.TestAfterDivZero,alpha.security.ArrayBoundV2,alpha.unix.cstring.OutOfBounds,alpha.core.PointerSub $f -o /dev/null" 2>&1
done > "$O/clang.txt"
for r in clang-tidy cppcheck gcc-analyzer clang; do
  grep -E 'warning:|error:|portability:' "$O/$r.txt" | sed -E 's/^[^ ]*\/([a-z]+\/[a-z_0-9]+\.[ch]):[0-9]+(:[0-9]+)?:/\1:/; s/^([a-z_\/0-9]+\.[ch]):[0-9]+(:[0-9]+)?:/\1:/' | sort > "$O/$r.norm"
  echo "$r: $(wc -l < "$O/$r.norm") findings"
done
