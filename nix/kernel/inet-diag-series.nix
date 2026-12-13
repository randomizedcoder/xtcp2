{
  lib,
  seriesFile ? "series",
  dir ? ../../kernel/inet-diag-all-netns,
}:
let
  names = lib.filter (line: line != "" && !(lib.hasPrefix "#" line)) (
    map lib.trim (lib.splitString "\n" (builtins.readFile (dir + "/${seriesFile}")))
  );
in
map (
  name:
  if builtins.match "[A-Za-z0-9][A-Za-z0-9._+-]*\\.patch" name == null then
    throw "inet-diag-all-netns: series entries must be plain .patch filenames: ${name}"
  else
    # Copy each file to its own store path: documentation or unrelated flake
    # source changes must not invalidate the kernel derivation.
    builtins.path {
      path = dir + "/${name}";
      inherit name;
    }
) names
