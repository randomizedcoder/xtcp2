# nix/darwin-module.nix
#
# xtcp2-macd as a nix-darwin service: the privileged reader that hands
# net.inet.tcp.pcblist_n to xtcp2-mac, which then runs as an ordinary user
# (docs/design-macos-tcp-collection.md, "Privilege separation").
#
# In a nix-darwin flake:
#
#   inputs.xtcp2.url = "github:randomizedcoder/xtcp2";
#   darwinConfigurations.<host> = nix-darwin.lib.darwinSystem {
#     modules = [
#       xtcp2.darwinModules.xtcp2-macd
#       {
#         services.xtcp2-macd.enable = true;
#         services.xtcp2-macd.package = xtcp2.packages.${pkgs.system}.xtcp2-macd;
#       }
#     ];
#   };
#
# The package option also defaults to pkgs.xtcp2-macd for a pkgs set that
# carries the xtcp2 overlay (inputs.xtcp2.overlays.default).
#
# `command`, not serviceConfig.ProgramArguments: nix-darwin wraps it in
# `/bin/wait4path /nix/store && exec ...`. At boot launchd starts daemons
# before the Nix volume is mounted; a bare /nix/store path then fails to
# exec and launchd gives up on the job.
{
  lib,
  config,
  pkgs,
  ...
}:

with lib;

let
  cfg = config.services.xtcp2-macd;
in
{
  options.services.xtcp2-macd = {
    enable = mkEnableOption "xtcp2-macd, the privileged macOS TCP socket reader for xtcp2-mac";

    package = mkOption {
      type = types.package;
      default =
        pkgs.xtcp2-macd or (throw ''
          services.xtcp2-macd.package: no xtcp2-macd in pkgs. Set it to
          xtcp2.packages.${pkgs.system}.xtcp2-macd, or add xtcp2.overlays.default
          to your pkgs set.
        '');
      description = "The package providing bin/xtcp2-macd.";
    };

    socket = mkOption {
      type = types.str;
      default = "/var/run/xtcp2-macd.sock";
      description = "Unix socket path the daemon serves; root-owned, in the access group, mode 0660.";
    };

    allowGroup = mkOption {
      type = types.str;
      default = "admin";
      description = ''
        Group whose members may fetch the PCB list, besides root. The socket
        is owned by this group. Every member can see every TCP socket on the
        host, including other users' connections, so it should be a group of
        administrators.
      '';
    };

    allowUid = mkOption {
      type = types.listOf types.int;
      default = [ ];
      description = "uids that may fetch, besides root and the access group.";
    };

    logFile = mkOption {
      type = types.str;
      default = "/var/log/xtcp2-macd.log";
      description = "Where launchd sends the daemon's log: one line per fetch and per refusal.";
    };
  };

  config = mkIf cfg.enable {
    launchd.daemons.xtcp2-macd = {
      command = concatStringsSep " " (
        [
          "${cfg.package}/bin/xtcp2-macd"
          "-socket"
          cfg.socket
          "-allow-group"
          cfg.allowGroup
        ]
        ++ concatMap (uid: [
          "-allow-uid"
          (toString uid)
        ]) cfg.allowUid
      );
      serviceConfig = {
        RunAtLoad = true;
        KeepAlive = true;
        ProcessType = "Background";
        StandardOutPath = cfg.logFile;
        StandardErrorPath = cfg.logFile;
      };
    };
  };
}
