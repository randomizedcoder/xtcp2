# nix/goip-parity-scope.nix
#
# goip-parity-scope (tools/parityscope): which goip-parity sections a change
# since a base ref can affect. `nix run .#goip-parity-scope -- -base
# origin/main` from a checkout previews it; the parity runner's
# `--changed-since REF` runs it and passes its answer on as `--section`.
#
# Built with the standard library alone (a test in tools/parityscope keeps
# it that way), so it needs no vendored module tree: the package's non-test
# sources are compiled under a module of their own. It reads the checkout
# with git at run time, so git is on its PATH.
{ pkgs, go }:

let
  bin =
    pkgs.runCommand "goip-parity-scope-bin"
      {
        nativeBuildInputs = [ go ];
        src = ../tools/parityscope;
      }
      ''
        export HOME=$TMPDIR GOCACHE=$TMPDIR/gocache GOFLAGS=-mod=mod GOTOOLCHAIN=local GOPROXY=off
        mkdir -p build $out/bin
        for f in $src/*.go; do
          case "$f" in *_test.go) ;; *) cp "$f" build/ ;; esac
        done
        cd build
        printf 'module goipparityscope\n\ngo ${go.version}\n' > go.mod
        CGO_ENABLED=0 go build -trimpath -o $out/bin/goip-parity-scope .
      '';
in
pkgs.writeShellApplication {
  name = "goip-parity-scope";
  runtimeInputs = [ pkgs.git ];
  text = ''
    exec ${bin}/bin/goip-parity-scope "$@"
  '';
}
