# Existing namespace/dump regressions, compiled once and run in the guest.
{ pkgs, vendoredSource }:
let
  versions = import ../versions.nix { inherit pkgs; };
in
pkgs.runCommand "inet-diag-xtcp2-regression-tests" { nativeBuildInputs = [ versions.go ]; } ''
  cp -r ${vendoredSource} ./xtcp2
  chmod -R u+w ./xtcp2
  cd xtcp2
  export GOTOOLCHAIN=local GOFLAGS=-mod=vendor CGO_ENABLED=0
  export GOCACHE="$TMPDIR/go-cache" GOMODCACHE="$TMPDIR/go-modcache"
  mkdir -p "$out/bin"
  go test -trimpath -c -o "$out/bin/xtcp.test" ./pkg/xtcp
  mkdir -p "$out/pkg/xtcp" "$out/pkg/xtcpnl/testdata/6_6_44"
  cp pkg/xtcpnl/testdata/6_6_44/netlink_sock_diag_reply_single_packet2.pcap \
    "$out/pkg/xtcpnl/testdata/6_6_44/"
  go version > "$out/go-version.txt"
''
