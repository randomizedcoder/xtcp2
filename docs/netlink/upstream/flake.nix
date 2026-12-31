{
  description = "Static analysis of an iproute2 tree, stock vs patched (usage: summary.md)";

  # Same revision as the host NixOS on 2026-12-02 (clang 21.1.8, gcc 16.2.0, cppcheck 2.22.0).
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/2786a2a72088ecf32aea5b3ec52099e6a7cff78f";

  outputs =
    { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
      tools = with pkgs; [
        gcc
        clang-tools # before clang: its wrappers find the libc headers
        clang
        cppcheck
        bear
        gnumake
        pkg-config
        bison
        flex
        jq
        coreutils
        gnugrep
        gnused
        findutils
      ];
      app =
        name: text:
        let
          drv = pkgs.writeShellApplication {
            inherit name text;
            runtimeInputs = tools;
          };
        in
        {
          type = "app";
          program = "${drv}/bin/${name}";
        };
    in
    {
      devShells.${system}.default = pkgs.mkShell {
        packages = tools ++ [ pkgs.libmnl ];
      };

      apps.${system} = {
        # build TREE: full gcc build under bear; writes TREE/compile_commands.json and TREE/va-gcc.log
        build = app "ipr2-build" ''
          cd "$1"
          # iproute2-next needs libbpf and libelf (2026-12-08)
          export PKG_CONFIG_PATH=${
            pkgs.lib.makeSearchPathOutput "dev" "lib/pkgconfig" (
              with pkgs;
              [
                libmnl
                libbpf
                elfutils
                zlib
                zstd
              ]
            )
          }
          [ -f config.mk ] || ./configure >configure.log 2>&1 || { cat configure.log; exit 1; }
          rc=0
          bear -- make -j"$(nproc)" \
            CCOPTS="-O2 -g -Wfloat-conversion -Wmaybe-uninitialized -Wuninitialized" \
            LDFLAGS="-Wl,-export-dynamic" >va-gcc.log 2>&1 || rc=$?
          echo "make rc=$rc, $(grep -c 'warning:' va-gcc.log || true) warnings (va-gcc.log)"
          exit "$rc"
        '';

        # static TREE OUT [FILE...]: clang-tidy, cppcheck, gcc -fanalyzer, clang warnings + analyzer.
        # Needs TREE/compile_commands.json. Writes OUT/<tool>.txt and OUT/<tool>.norm (no line numbers).
        static = app "ipr2-static" ''
          tree=$1
          mkdir -p "$2"
          out=$(realpath "$2")
          shift 2
          cd "$tree"
          files=("$@")
          [ "''${#files[@]}" -gt 0 ] || files=(lib/utils.c lib/utils_math.c ip/iproute.c)
          inc=(-Iinclude -Iinclude/uapi -D_GNU_SOURCE -DHAVE_SETNS -DHAVE_HANDLE_AT
            '-DCONF_USR_DIR="/usr/share/iproute2"' '-DCONF_ETC_DIR="/etc/iproute2"'
            '-DNETNS_RUN_DIR="/var/run/netns"' '-DNETNS_ETC_DIR="/etc/netns"')
          tidy='-*,bugprone-*,cert-*,clang-analyzer-*,misc-redundant-expression'
          tidy+=',-bugprone-easily-swappable-parameters,-bugprone-reserved-identifier'
          tidy+=',-bugprone-macro-parentheses,-bugprone-branch-clone,-bugprone-assignment-in-if-condition'
          tidy+=',-bugprone-multi-level-implicit-pointer-conversion,-cert-err33-c,-cert-dcl37-c,-cert-dcl51-cpp'
          tidy+=',-clang-analyzer-security.insecureAPI.DeprecatedOrUnsafeBufferHandling'
          sa='core,unix,security,deadcode,nullability,optin.taint,alpha.core.BoolAssignment'
          sa+=',alpha.core.Conversion,alpha.core.SizeofPtr,alpha.core.TestAfterDivZero'
          sa+=',alpha.security.ArrayBoundV2,alpha.unix.cstring.OutOfBounds,alpha.core.PointerSub'

          clang-tidy -p . --quiet -checks="$tidy" "''${files[@]}" >"$out/clang-tidy.txt" 2>/dev/null || true
          cppcheck --enable=warning,portability --inconclusive --library=posix --quiet \
            -Iinclude -Iinclude/uapi -D_GNU_SOURCE --suppress=missingIncludeSystem \
            --template='{file}:{line}: {severity}: {message} [{id}]' "''${files[@]}" >"$out/cppcheck.txt" 2>&1 || true
          for f in "''${files[@]}"; do
            gcc "''${inc[@]}" -O2 -fanalyzer -c "$f" -o /dev/null 2>&1 || true
          done >"$out/gcc-analyzer.txt"
          for f in "''${files[@]}"; do
            clang "''${inc[@]}" -O2 -fsyntax-only -Wno-everything -Wdangling -Wreturn-stack-address \
              -Wconversion -Wfloat-conversion -Wimplicit-const-int-float-conversion \
              -Wimplicit-int-float-conversion -Wsometimes-uninitialized -Wconditional-uninitialized \
              -Xclang -fexperimental-lifetime-safety "$f" 2>&1 || true
            clang "''${inc[@]}" --analyze -Xanalyzer -analyzer-output=text \
              -Xanalyzer -analyzer-checker="$sa" \
              -Xanalyzer -analyzer-disable-checker=security.insecureAPI.DeprecatedOrUnsafeBufferHandling \
              "$f" -o /dev/null 2>&1 || true
          done >"$out/clang.txt"
          for r in clang-tidy cppcheck gcc-analyzer clang; do
            { grep -E 'warning:|error:|portability:' "$out/$r.txt" || true; } |
              sed -E 's/^[^ ]*\/([a-z]+\/[a-z_0-9]+\.[ch]):[0-9]+(:[0-9]+)?:/\1:/; s/^([a-z_\/0-9]+\.[ch]):[0-9]+(:[0-9]+)?:/\1:/' |
              sort >"$out/$r.norm"
            echo "$r: $(wc -l <"$out/$r.norm") findings"
          done
        '';

        # compare OUT_STOCK OUT_PATCHED: findings only on one side, per tool. rc 1 if the patch adds any.
        compare = app "ipr2-compare" ''
          new=0
          for r in clang-tidy cppcheck gcc-analyzer clang; do
            echo "== $r: stock $(wc -l <"$1/$r.norm"), patched $(wc -l <"$2/$r.norm")"
            echo "only on stock (fixed):"
            comm -23 "$1/$r.norm" "$2/$r.norm" | uniq -c
            echo "only on patched (new):"
            comm -13 "$1/$r.norm" "$2/$r.norm" | uniq -c
            new=$((new + $(comm -13 "$1/$r.norm" "$2/$r.norm" | wc -l)))
          done
          echo "new findings with the patch: $new"
          [ "$new" -eq 0 ]
        '';

        # float-to-int TREE: every float-to-integer conversion (clang-query over compile_commands.json).
        float-to-int = app "ipr2-float-to-int" ''
          cd "$1"
          q=$(mktemp)
          cat >"$q" <<'EOF'
          set output diag
          set bind-root true
          match castExpr(hasType(isInteger()), hasSourceExpression(hasType(realFloatingPointType())), isExpansionInMainFile())
          EOF
          export q top=$PWD
          one() {
            rel=$(realpath --relative-to="$top" "$1/$2")
            clang-query -p "$top" -f "$q" "$1/$2" 2>/dev/null |
              sed -n -E "s|^[^ ]+:([0-9]+):[0-9]+: note: \"root\" binds here.*|$rel:\1|p"
          }
          export -f one
          # shellcheck disable=SC2016
          jq -r '.[] | "\(.directory)\t\(.file)"' compile_commands.json | sort -u |
            xargs -P "$(nproc)" -d '\n' -n 1 bash -c 'IFS=$(printf "\t") read -r d f <<<"$1"; one "$d" "$f"' _ |
            sort -u -t: -k1,1 -k2,2n
          rm -f "$q"
        '';
      };
    };
}
