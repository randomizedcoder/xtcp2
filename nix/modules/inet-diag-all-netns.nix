# Opt-in kernel patch injection for the inet_diag experiment.
# Import through mkVm.nix's extraModules in the dedicated test guest only.
{
  config,
  lib,
  ...
}:
let
  cfg = config.boot.inetDiagAllNetns;
  series = import ../kernel/inet-diag-series.nix {
    inherit lib;
    seriesFile = "kernel-series";
  };
in
{
  options.boot.inetDiagAllNetns = {
    enable = lib.mkEnableOption "the experimental host-wide TCP diagnostic kernel patches";
    expectedKernelVersion = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      description = "Exact base kernel version this patch series was prepared for; required when enabled.";
    };
    patches = lib.mkOption {
      type = lib.types.listOf lib.types.path;
      default = series;
      description = "Ordered patch files; defaults to kernel/inet-diag-all-netns/kernel-series.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = cfg.patches != [ ];
        message = "inet-diag-all-netns: the patch series is empty; no implementation exists yet.";
      }
      {
        assertion = cfg.expectedKernelVersion != null;
        message = "inet-diag-all-netns: set expectedKernelVersion to the reviewed base kernel version.";
      }
      {
        assertion =
          cfg.expectedKernelVersion == null
          || config.boot.kernelPackages.kernel.version == cfg.expectedKernelVersion;
        message = "inet-diag-all-netns: the selected kernel version differs from expectedKernelVersion; rebase and review the series first.";
      }
      {
        assertion = lib.all builtins.pathExists cfg.patches;
        message = "inet-diag-all-netns: a patch file does not exist.";
      }
    ];
    boot.kernelPatches = lib.imap0 (index: patch: {
      name = "inet-diag-all-netns-${toString index}";
      inherit patch;
    }) cfg.patches;
  };
}
