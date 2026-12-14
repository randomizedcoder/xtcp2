# Keep the rebased candidate separate from the previously validated baseline.
# variant "next" is the cursor-walk series; "snapshot" is the first prototype
# on the same base, kept so benchmarks can compare the two.
{
  pkgs,
  lib,
  goSource,
  xtcp2Package,
  variant ? "next",
}:
let
  snapshot = variant == "snapshot";
  directory =
    ../../kernel/inet-diag-all-netns
    + (if variant == "next" then "/net-next" else "/net-next-${variant}");
  prefix = "inet-diag-all-netns-${variant}";
  candidate = import ./inet-diag-all-netns.nix {
    inherit
      pkgs
      lib
      goSource
      xtcp2Package
      ;
    namePrefix = prefix;
    selftestStyle = if snapshot then "standalone" else "ksft";
    patchDirectory = directory;
    sourceSpec = builtins.fromJSON (builtins.readFile (directory + "/source.json"));
  };
  rename = lib.mapAttrs' (
    name: value: lib.nameValuePair (lib.replaceStrings [ "inet-diag-all-netns" ] [ prefix ] name) value
  );
in
{
  packages = rename candidate.packages;
  checks = rename candidate.checks;
  apps = rename candidate.apps;
}
