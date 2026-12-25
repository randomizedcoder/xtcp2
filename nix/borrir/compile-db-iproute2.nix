# nix/borrir/compile-db-iproute2.nix
#
# Self-contained compilation database of iproute2 main, for the borrIR run
# (and, later, any other compile_commands.json consumer).
#
# iproute2 is a plain Makefile build with a ./configure wrapper, so we
# configure and run a full `bear -- make` (the same shape as the FRR
# harness's compile-db) with nixpkgs' iproute2 dependency set, then install
# the configured, built tree minus object files with compile_commands.json
# rewritten from the sandbox path to $out, so every 'file'/'directory'/-I
# resolves. The tree sits at $out root so report lines read repo-relative
# (tc/tc_qdisc.c).
#
# The build runs with gcc (bear records the wrapper); the borrir driver
# recompiles each TU with clang from the recorded flags, so the recorded
# compiler does not matter — only the -I/-D/-U set does.
{ pkgs, src }:

pkgs.stdenv.mkDerivation {
  name = "iproute2-compile-db";
  inherit src;

  enableParallelBuilding = true;

  nativeBuildInputs = with pkgs; [
    bison
    flex
    pkg-config
    bear
    jq
  ];

  # The same set the nixpkgs iproute2 package builds with, so ./configure
  # finds the same libraries the distro build finds (libmnl, libbpf, elf,
  # iptables' headers for tc, db for the ematch cmp helper).
  buildInputs = with pkgs; [
    db
    iptables
    libmnl
    elfutils
    libbpf
    python3
  ];

  postPatch = ''
    substituteInPlace Makefile --replace-fail "CC := gcc" "CC ?= $CC"
  '';

  buildPhase = ''
    runHook preBuild
    srcTop="$PWD"
    ./configure --color auto
    bear --output "$srcTop/compile_commands.json" -- make -j"$NIX_BUILD_CORES"
    # make deletes emp_ematch.lex.c as an intermediate (.l -> .lex.c -> .lex.o,
    # while emp_ematch.tab.c is named as a prerequisite and survives), leaving
    # the compile database with an entry whose file is gone. Regenerate it as
    # a primary goal so the tc ematch lexer stays analyzable - the very code
    # the tc-ematch-write findings (W123-W155) are about.
    make -C tc emp_ematch.lex.c
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    find . \( -name '*.o' -o -name '*.a' -o -name '*.so*' \) -delete
    mkdir -p "$out"
    cp -r . "$out/"
    # bear records the nix cc-wrapper and the sandbox path; analysers want
    # the relocated tree. Make every 'file' absolute (bear records them
    # relative to 'directory') so runners can filter on path prefixes.
    sed "s|$srcTop|$out|g" compile_commands.json \
      | jq 'map(.file = (if (.file | startswith("/")) then .file else .directory + "/" + .file end))' \
      > "$out/compile_commands.json"
    echo "compile_commands.json entries: $(jq length "$out/compile_commands.json")"
    runHook postInstall
  '';
}
