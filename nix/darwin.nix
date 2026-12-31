# nix/darwin.nix
#
# The macOS slice of the flake. nix/default.nix returns this whole module
# instead of the Linux aggregator when the build host is Darwin, so none of
# the Linux-only surface (microvms, kernel modules, OCI images, borrir, the
# lint baseline) is ever evaluated there.
#
# What a Mac gets:
#   packages.xtcp2-mac          the collector (also `packages.default`)
#   packages.xtcp2-macd          the privileged reader (run by launchd)
#   packages.xtcp2-macd-launchd  the launchd job that runs it, for a Mac that
#                                has nix but not nix-darwin
#   packages.xtcp2-macd-pkg      the installer .pkg for a Mac with neither
#   devShells.default           Go + lint + protobuf tools that exist on darwin
#   checks.test-bsdtcp          go test ./pkg/bsdtcp/... ./cmd/xtcp2-mac/...
#   checks.bsdtcp-layout        C layout oracle vs the Go decoder's constants
#   checks.xtcp2-mac-help        both binaries start and print -help
#   checks.xtcp2-macd-pkg        the installer builds
#   checks.homebrew-formula     the Homebrew formula parses
#
# The same binaries are cross-compiled from Linux as
# packages.xtcp2-mac-aarch64-darwin / xtcp2-macd-aarch64-darwin (nix/binaries.nix),
# so a Mac without nix can run them too. The nix-darwin service is
# flake output darwinModules.xtcp2-macd (nix/darwin-module.nix).
#
{
  pkgs,
  lib,
  src,
}:

let
  versions = import ./versions.nix { inherit pkgs; };
  mkGoBinary = import ./lib/mkGoBinary.nix { inherit pkgs lib; };
  goSrc = import ./lib/goSource.nix { inherit lib src; };
  inherit
    (import ./lib/goModules.nix {
      inherit pkgs;
      src = goSrc;
      vendorHash = versions.goVendorHash;
    })
    vendoredSource
    ;

  xtcp2-mac = mkGoBinary {
    name = "xtcp2-mac";
    src = goSrc;
  };
  xtcp2-macd = mkGoBinary {
    name = "xtcp2-macd";
    src = goSrc;
  };

  # The C oracle (pkg/bsdtcp/darwin/layout/layout.c) declares the kernel's
  # sysctl structs verbatim from XNU and prints sizeof/offsetof. The decoder's
  # constants are derived from the same declarations, so the two tables must
  # match exactly. arm64 is run; x86_64 is compiled to prove it still builds
  # for that target (the layout is the same on both: every struct is under
  # #pragma pack(4) and none holds a pointer).
  layoutC = "${src}/pkg/bsdtcp/darwin/layout/layout.c";

  # ---- launchd, without nix-darwin -------------------------------------
  #
  # One job definition, two ways to find the binary. With nix the binary is
  # in /nix/store, which launchd can address before the Nix volume is mounted
  # at boot, so the job waits for it (what nix-darwin's launchd.daemons does
  # with `command`); the .pkg copies the binary under /Library, which is on
  # the boot volume, so it needs no wait. See docs/macos-install.md.
  version = lib.trim (builtins.readFile "${src}/VERSION");
  socket = "/var/run/xtcp2-macd.sock";
  allowGroup = "admin";
  label = "com.randomizedcoder.xtcp2-macd";
  logFile = "/var/log/xtcp2-macd.log";

  daemonArgs = "-socket ${socket} -allow-group ${allowGroup}";

  launchdPlist =
    { binary, wait4path }:
    let
      command =
        lib.optionalString wait4path "/bin/wait4path /nix/store && "
        + "exec ${lib.escapeShellArg binary} ${daemonArgs}";
      escape = builtins.replaceStrings [ "&" ] [ "&amp;" ];
    in
    pkgs.writeText "${label}.plist" ''
      <?xml version="1.0" encoding="UTF-8"?>
      <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
      <plist version="1.0">
      <dict>
        <key>Label</key>
        <string>${label}</string>
        <key>ProgramArguments</key>
        <array>
          <string>/bin/sh</string>
          <string>-c</string>
          <string>${escape command}</string>
        </array>
        <key>RunAtLoad</key>
        <true/>
        <key>KeepAlive</key>
        <true/>
        <key>ProcessType</key>
        <string>Background</string>
        <key>StandardOutPath</key>
        <string>${logFile}</string>
        <key>StandardErrorPath</key>
        <string>${logFile}</string>
      </dict>
      </plist>
    '';
  # For a Mac with nix but without nix-darwin:
  #   nix build .#xtcp2-macd-launchd
  #   sudo cp result/Library/LaunchDaemons/*.plist /Library/LaunchDaemons/
  #   sudo launchctl bootstrap system /Library/LaunchDaemons/<label>.plist
  launchdJob = pkgs.runCommand "xtcp2-macd-launchd" { } ''
    mkdir -p $out/Library/LaunchDaemons
    cp ${
      launchdPlist {
        binary = "${xtcp2-macd}/bin/xtcp2-macd";
        wait4path = true;
      }
    } $out/Library/LaunchDaemons/${label}.plist
  '';

  # The installer for a Mac with neither: xtcp2-macd in
  # /Library/PrivilegedHelperTools, xtcp2-mac in /usr/local/bin, the
  # launchd job in /Library/LaunchDaemons, started by postinstall.
  installer =
    pkgs.runCommand "xtcp2-macd-${version}.pkg"
      {
        nativeBuildInputs = [ ];
      }
      ''
        export PATH=/usr/bin:/bin:/usr/sbin:/sbin
        stage=$PWD/stage
        mkdir -p $stage/Library/PrivilegedHelperTools $stage/Library/LaunchDaemons $stage/usr/local/bin
        cp ${xtcp2-macd}/bin/xtcp2-macd $stage/Library/PrivilegedHelperTools/xtcp2-macd
        cp ${xtcp2-mac}/bin/xtcp2-mac $stage/usr/local/bin/xtcp2-mac
        cp ${
          launchdPlist {
            binary = "/Library/PrivilegedHelperTools/xtcp2-macd";
            wait4path = false;
          }
        } $stage/Library/LaunchDaemons/${label}.plist
        chmod 644 $stage/Library/LaunchDaemons/${label}.plist
        scripts=$PWD/scripts
        mkdir $scripts
        cat > $scripts/postinstall <<'EOF'
        #!/bin/sh
        launchctl bootout system/${label} 2>/dev/null || true
        launchctl bootstrap system /Library/LaunchDaemons/${label}.plist
        EOF
        chmod 755 $scripts/postinstall
        pkgbuild \
          --root $stage \
          --scripts $scripts \
          --identifier ${label} \
          --version ${version} \
          --install-location / \
          $out
      '';
in
{
  packages = {
    inherit xtcp2-mac xtcp2-macd;
    default = xtcp2-mac;
    xtcp2-macd-launchd = launchdJob;
    xtcp2-macd-pkg = installer;
  };

  devShells.default = import ./devshell.nix { inherit pkgs; };

  checks = {
    test-bsdtcp =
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
        '';

    bsdtcp-layout =
      pkgs.runCommand "xtcp2-bsdtcp-layout"
        {
          nativeBuildInputs = [
            pkgs.stdenv.cc
            xtcp2-mac
          ];
          inherit layoutC;
        }
        ''
          cc -arch arm64 -O0 "$layoutC" -o layout-arm64
          cc -arch x86_64 -O0 -c "$layoutC" -o layout-x86_64.o
          ./layout-arm64 > c.txt
          xtcp2-mac -layout > go.txt
          if ! diff -u c.txt go.txt; then
            echo "bsdtcp-layout: C oracle and Go decoder constants disagree" >&2
            exit 1
          fi
          cp c.txt $out
        '';

    xtcp2-mac-help =
      pkgs.runCommand "xtcp2-xtcp2-mac-help"
        {
          nativeBuildInputs = [
            xtcp2-mac
            xtcp2-macd
          ];
        }
        ''
          xtcp2-mac -help > $out
          grep -q -- "-replay" $out
          grep -q -- "-daemon" $out
          xtcp2-macd -help > daemon.txt
          grep -q -- "-allow-group" daemon.txt
        '';

    # The installer carries all three pieces, the postinstall starts the
    # job, and the plist is well-formed XML naming the copy in /Library.
    # pkgutil is not available in the build sandbox; a .pkg is a xar
    # archive of gzip'd cpio payloads, which xar and cpio read fine.
    xtcp2-macd-pkg =
      pkgs.runCommand "xtcp2-xtcp2-macd-pkg-check"
        {
          nativeBuildInputs = [
            pkgs.xar
            pkgs.cpio
            pkgs.gzip
            pkgs.libxml2
          ];
          installerPkg = installer;
        }
        ''
            xar -xf $installerPkg Payload Scripts PackageInfo
            gzip -dc Payload | cpio -t > paths.txt
            for path in \
              ./Library/PrivilegedHelperTools/xtcp2-macd \
              ./usr/local/bin/xtcp2-mac \
              ./Library/LaunchDaemons/${label}.plist
            do
              grep -qx "$path" paths.txt || {
                echo "xtcp2-macd-pkg: $path missing from the installer" >&2
                cat paths.txt >&2
                exit 1
              }
            done
            gzip -dc Payload | cpio -i --to-stdout ./Library/LaunchDaemons/${label}.plist > job.plist
            xmllint --noout --nonet job.plist
            grep -q "/Library/PrivilegedHelperTools/xtcp2-macd" job.plist
            gzip -dc Scripts | cpio -i --to-stdout ./postinstall > postinstall
            grep -q "launchctl bootstrap system /Library/LaunchDaemons/${label}.plist" postinstall
            grep -q "identifier=\"${label}\"" PackageInfo
          grep -q "version=\"${version}\"" PackageInfo
            cp paths.txt $out
        '';

    # `brew install --build-from-source` needs a formula that at least
    # parses; the build itself is the same mkGoBinary above.
    homebrew-formula =
      pkgs.runCommand "xtcp2-homebrew-formula-check"
        {
          nativeBuildInputs = [ pkgs.ruby ];
          formula = "${src}/packaging/homebrew/Formula/xtcp2-macd.rb";
        }
        ''
          ruby -c "$formula" > $out
        '';
  };

  apps = { };
}
