# nix/checks/bsdtcp-tests.nix
#
# `go test` for the macOS collector: the PCB-list parser (pkg/bsdtcp), the
# privileged reader's protocol and access rules (pkg/bsdtcp/daemon), and the
# two commands. All of it runs on Linux against the committed captures; the
# one thing that needs a Mac and root, the sysctl itself, is injected.
#
{
  pkgs,
  vendoredSource,
}:

let
  versions = import ../versions.nix { inherit pkgs; };
in
pkgs.runCommand "xtcp2-test-bsdtcp"
  {
    nativeBuildInputs = [ versions.go ];
    inherit vendoredSource;
  }
  ''
    cp -r $vendoredSource ./xtcp2 && chmod -R +w ./xtcp2
    cd ./xtcp2
    export HOME=$(mktemp -d)
    export CGO_ENABLED=0
    export GOFLAGS=-mod=vendor
    go test -v ./pkg/bsdtcp/... ./cmd/xtcp2-mac/... ./cmd/xtcp2-macd/... > $out 2>&1 || (cat $out && exit 1)
  ''
