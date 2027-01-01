# nix/iproute2-7-3-0.nix
#
# iproute2 7.3.0, the parity target before 7.4.0 (nix/iproute2-7-4-0.nix).
# It stays because the committed corpus was captured with it and is still
# replayed: the workbench's ws-ip730/ trees (`nlcap-ws batch --ip`, via the
# flake's `.#iproute2_7_3_0`) and the crafted monitor files
# (nix/checks/goip-monitorfile.nix). nixpkgs' recipe has no patches, so only
# the tarball changes.
{ pkgs }:
pkgs.iproute2.overrideAttrs (_: {
  version = "7.3.0";
  src = pkgs.fetchurl {
    url = "mirror://kernel/linux/utils/net/iproute2/iproute2-7.3.0.tar.xz";
    hash = "sha256-XBeJ0pC7oEimE17Rq4GwQC3Q+1KNHxQhdlxCsfw9Yok=";
  };
})
