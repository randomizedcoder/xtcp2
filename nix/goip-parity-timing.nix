# nix/goip-parity-timing.nix
#
# goip-parity-timing (tools/paritytiming): where a parity run's time went,
# from the log the parity runner's --timing writes. The runner prints its
# report; `nix run .#goip-parity-timing -- LOG` reads a saved one.
#
# Built with the standard library alone, as goip-parity-scope.nix is and for
# its reason: no vendored module tree.
{ pkgs, go }:

pkgs.runCommand "goip-parity-timing"
  {
    nativeBuildInputs = [ go ];
    src = ../tools/paritytiming;
  }
  ''
    export HOME=$TMPDIR GOCACHE=$TMPDIR/gocache GOFLAGS=-mod=mod GOTOOLCHAIN=local GOPROXY=off
    mkdir -p build $out/bin
    for f in $src/*.go; do
      case "$f" in *_test.go) ;; *) cp "$f" build/ ;; esac
    done
    cd build
    printf 'module goipparitytiming\n\ngo ${go.version}\n' > go.mod
    CGO_ENABLED=0 go build -trimpath -o $out/bin/goip-parity-timing .
  ''
