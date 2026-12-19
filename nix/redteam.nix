# nix/redteam.nix
#
# Red-team harness wiring. The program lives in docs/redteam-plan.md (threat
# model + scenario catalog) and docs/redteam-implementation.md (phases and
# definition of done); the build decisions here are documented in
# docs/redteam-harness.md. What this file adds:
#
#   packages.redteam-oci                the oci-xtcp2 image as a single .tar.gz
#                                        (streamLayeredImage output is a script,
#                                        not a file — see D2 in the harness doc)
#   packages.redteam-oci-tcp-stress     the tcp_server/tcp_client image the RT-11
#                                        victim work population runs, same form
#   packages.redteam-attacker-tools     tar of static xtcp2 client binaries;
#                                        refuses to build if any binary stops
#                                        being statically linked (a dynamic ELF
#                                        would not run on the Ubuntu guests);
#                                        includes the goip_write-tagged goip
#                                        (rt-6-6 docker-cp's it into the
#                                        shell-less daemon container — the
#                                        rt-5-3 busybox pattern)
#   apps.redteam-rt-<family>-<num>      one per vagrant/scenarios/rt-*.sh
#   apps.redteam-{destroy,status,lint}  harness lifecycle helpers
#   checks.redteam-lint                 hermetic shellcheck of vagrant/**.sh
#   checks.redteam-lib-test             the offline tests of vagrant/lib/
#                                        (metrics.sh, assert.sh) with a stubbed
#                                        vm_exec: runs anywhere, no /dev/kvm.
#                                        These two are the red-team members of
#                                        `nix flake check`; VM scenarios need
#                                        KVM, libvirtd and the network, so they
#                                        are apps, not checks
#
# Runners execute from the repo root on the harness host (l) and require
# /dev/kvm, a reachable qemu:///system and the network (vagrant box download).
# They run the scenario script from the *working tree* ($PWD), not the store
# copy — same `path:.`-vs-`.` reasoning as focused-quality in nix/default.nix:
# WIP scenarios are only discoverable when the flake source includes them, so
# use `nix run path:.#redteam-…` during development.
#
{
  pkgs,
  lib,
  src, # full tree — goSource's Go-only filter must not strip vagrant/
  # vagrant with the vagrant-libvirt plugin bundled (the nixpkgs withLibvirt
  # default on Linux). Unfree (bsl11): nix/default.nix passes an allowUnfree
  # instance scoped to these apps, so nothing else in the flake needs it.
  vagrant,
  xtcp2client, # binaries.xtcp2client (static, CGO_ENABLED=0)
  xtcp2ctl, # binaries.xtcp2ctl     (static, CGO_ENABLED=0)
  sockfill, # binaries.sockfill (static; holds N TCP pairs — rt-11-2/4/8)
  ipfeed-fixture, # binaries.ipfeed-fixture (static; crafts ASN artifacts — rt-7-1..3)
  ipmeta-bootstrap, # binaries.ipmeta-bootstrap (static; the trusted writer —
                    # rt-7-2's fix row builds the operator's bootstrap
                    # through the production path: collector artifact in,
                    # checksummed lookup artifact out)
  slowloris, # binaries.slowloris (static; partial-header drip — rt-4-2)
  grpcidle, # binaries.grpcidle (static; idle gRPC conns — rt-11-2)
  grpcstorm, # binaries.grpcstorm (static; FlatRecords stream storm/wedge — rt-4-3/4-4/11-3)
  grpcraw, # binaries.grpcraw (static; raw HTTP/2/gRPC frame shapes —
            # rt-8-4 malformed storm)
  arppoison, # binaries.arppoison (static; gratuitous-ARP L2 blackhole — rt-11-5)
  goip, # binaries.goip (static, goip_write-tagged — rt-6-6 runs the write
        # verbs in the daemon's container: request files only, never applies)
  oci-xtcp2, # containers.oci-xtcp2: streamLayeredImage script
  oci-xtcp2-tcp-stress, # containers.oci-xtcp2-tcp-stress, same form
}:

let
  # Materialize a streamLayeredImage (a script that streams the tar to stdout)
  # as one deterministic .tar.gz file. gzip -n keeps it byte-stable so the
  # runner's scp-upload decision (same store path = skip) stays cheap.
  streamToTarGz =
    name: image:
    pkgs.runCommand name { nativeBuildInputs = [ pkgs.gzip ]; } ''
      ${image} | gzip -n > $out
    '';

  redteamOci = streamToTarGz "xtcp2-oci.tar.gz" oci-xtcp2;
  redteamTcpStressOci = streamToTarGz "xtcp2-tcp-stress.tar.gz" oci-xtcp2-tcp-stress;

  # Static client binaries the attacker VM and the co-tenant attacker container
  # run. The build-time linkage assertion is the whole point: these unpack on
  # stock Ubuntu, where a dynamic ELF would die on a missing /nix/store loader.
  # busybox is the swiss army knife rt-5-3's blast-radius battery docker-cp's
  # into the (shell-less, scratch) daemon container to exec probes there.
  attackerToolsBinaries = {
    inherit
      xtcp2client
      xtcp2ctl
      sockfill
      ipfeed-fixture
      ipmeta-bootstrap
      slowloris
      grpcidle
      grpcstorm
      grpcraw
      arppoison
      goip
      ;
    busybox = pkgs.pkgsStatic.busybox; # static musl build; argv[0] must be busybox
    socat = pkgs.pkgsStatic.socat; # static musl build; rt-11-13 docker-cp's it into the neighbor container (the fake-socket bind)
    # rt-1-3's enumeration probe: nixpkgs' grpcurl is DYNAMIC (env.CGO_ENABLED
    # defaults to go.CGO_ENABLED=1) and would die on the Ubuntu guests — the
    # env override makes it static and rides the tar's static-ELF assertion.
    grpcurl = pkgs.grpcurl.overrideAttrs (old: {
      env = (old.env or { }) // { CGO_ENABLED = 0; };
    });
  };
  attackerTools =
    pkgs.runCommand "xtcp2-redteam-attacker-tools.tar"
      {
        nativeBuildInputs = [
          pkgs.file
          pkgs.gnutar
        ];
      }
      ''
        set -eu
        # nixpkgs' grpcurl is dynamically linked and deliberately NOT here; the
        # gRPC scenarios get a static build of their own when Phase 1 needs them
        # (see docs/redteam-harness.md "Open questions").
        for b in ${
          lib.concatStringsSep " " (
            lib.mapAttrsToList (name: drv: "${drv}/bin/${name}") attackerToolsBinaries
          )
        }; do
          # The check covers exactly what the tar copies: every binary below
          # must be a static ELF or it would not run on the Ubuntu guests.
          # (socat's bin/ also ships a shell script — checked per-name, not by
          # the glob, so only the real binary gates the build.)
          file -L "$b" | grep -q 'statically linked' || {
            echo "redteam-attacker-tools: $b is not a static ELF — it would not run on the Ubuntu guests" >&2
            exit 1
          }
        done
        # -L follows symlinks: busybox's /bin is one real ELF plus one symlink
        # per applet, and every applet must pass the check too (argv[0] is the
        # applet name when docker exec runs /bin/busybox rm etc.).
        for b in ${pkgs.pkgsStatic.busybox}/bin/*; do
          file -L "$b" | grep -q 'statically linked' || {
            echo "redteam-attacker-tools: $b is not a static ELF — it would not run on the Ubuntu guests" >&2
            exit 1
          }
        done
        mkdir -p xtcp2-redteam/bin
        for b in ${
          lib.concatStringsSep " " (
            lib.mapAttrsToList (name: drv: "${drv}/bin/${name}") attackerToolsBinaries
          )
        }; do
          cp "$b" "xtcp2-redteam/bin/$(basename "$b")"
        done
        tar -C xtcp2-redteam -cf $out .
      '';

  # vagrant/scenarios/rt-<family>-<num>-<slug>.sh -> rt-<family>-<num>
  scenarioId =
    file:
    let
      parts = lib.splitString "-" (lib.removeSuffix ".sh" (baseNameOf file));
    in
    "rt-${builtins.elemAt parts 1}-${builtins.elemAt parts 2}";

  scenariosDir = src + "/vagrant/scenarios";
  scenarioFiles =
    if lib.pathExists scenariosDir then lib.filesystem.listFilesRecursive scenariosDir else [ ];

  # One app per scenario. The tarball store paths are baked in as build-time
  # inputs (no run-time `nix build` inside the runner), the VM state lives in
  # vagrant/.gen (VAGRANT_CWD/VAGRANT_HOME), and the scenario script itself
  # runs from the working tree so WIP edits are picked up without a rebuild.
  mkScenarioRunner =
    file:
    let
      id = scenarioId file;
    in
    pkgs.writeShellApplication {
      name = "redteam-${id}";
      runtimeInputs = [
        pkgs.bash
        pkgs.coreutils
        vagrant
        pkgs.openssh
      ];
      text = ''
        if [ ! -f flake.nix ]; then
          echo "redteam-${id}: must be run from the xtcp2 repo root" >&2
          exit 2
        fi
        export XTCP2_REPO_ROOT="$PWD"
        export XTCP2_OCI_TAR="${redteamOci}"
        export XTCP2_TCP_STRESS_TAR="${redteamTcpStressOci}"
        export XTCP2_ATTACKER_TOOLS_TAR="${attackerTools}"
        export VAGRANT_CWD="$XTCP2_REPO_ROOT/vagrant"
        export VAGRANT_HOME="$VAGRANT_CWD/.gen/.vagrant.d"
        mkdir -p "$VAGRANT_HOME"
        exec bash "$XTCP2_REPO_ROOT/vagrant/scenarios/${baseNameOf file}"
      '';
    };

  scenarioApps = lib.listToAttrs (
    map (file: {
      name = "redteam-${scenarioId file}";
      value = {
        type = "app";
        program = "${mkScenarioRunner file}/bin/redteam-${scenarioId file}";
      };
    }) scenarioFiles
  );

  # The lint both `checks.redteam-lint` and `nix run .#redteam-lint` run —
  # one derivation so the check and the app cannot drift. Plain repo scripts
  # are NOT covered by writeShellApplication's build-time shellcheck, which
  # is why they need this pass; the nix-built runners are checked at build.
  redteamLint = pkgs.writeShellApplication {
    name = "redteam-lint";
    runtimeInputs = [
      pkgs.findutils
      pkgs.gnugrep
      pkgs.shellcheck
    ];
    text = ''
      echo "shellcheck vagrant/"
      find "${src}/vagrant" -name '*.sh' -print0 |
        xargs -0 shellcheck -x
      echo "bash -n vagrant/"
      find "${src}/vagrant" -name '*.sh' -print0 |
        xargs -0 -n1 bash -n
      echo "redteam-lint: OK"
    '';
  };

  # The offline lib tests both `checks.redteam-lib-test` and
  # `nix run .#redteam-lib-test` run. Plain bash + TAP against fixtures in
  # vagrant/lib/tests/testdata; the transport is a stub, so no VM, libvirt,
  # network or /dev/kvm is needed — a reviewer's sandbox can run it.
  redteamLibTest = pkgs.writeShellApplication {
    name = "redteam-lib-test";
    runtimeInputs = [
      pkgs.bash
      pkgs.coreutils
      pkgs.gawk
      pkgs.gnugrep
    ];
    text = ''
      bash "${src}/vagrant/lib/tests/run.sh"
    '';
  };
in
{
  packages = {
    redteam-oci = redteamOci;
    redteam-oci-tcp-stress = redteamTcpStressOci;
    redteam-attacker-tools = attackerTools;
  };

  apps = scenarioApps // {
    # The sustained fuzz campaign (rt-8-3, task 7.3): every Go fuzz target
    # in the tree, the campaign time split across them (tools/fuzz-long.sh
    # discovers the targets, so a new one joins the night it lands). The
    # nightly GitHub Actions job (.github/workflows/fuzz-nightly.yml) runs
    # this same script; `nix run .#fuzz-long` is the local/cron form
    # (FUZZ_SECONDS/FUZZ_MIN_PER/FUZZ_PKGS tune it, FUZZ_DRY_RUN lists).
    fuzz-long = {
      type = "app";
      program = "${
        pkgs.writeShellApplication {
          name = "fuzz-long";
          runtimeInputs = [
            pkgs.bash
            pkgs.go
            pkgs.git
            pkgs.gnugrep
          ];
          text = ''
            if [ ! -f flake.nix ]; then
              echo "fuzz-long: must be run from the xtcp2 repo root" >&2
              exit 2
            fi
            exec bash "$PWD/tools/fuzz-long.sh"
          '';
        }
      }/bin/fuzz-long";
    };
    # Phase sweep: every scenario at its default row, sequentially (one KVM
    # slot), one TAP stream per scenario. The Phase 1 DoD line: the whole
    # phase in one invocation.
    redteam-matrix = {
      type = "app";
      program = "${
        pkgs.writeShellApplication {
          name = "redteam-matrix";
          runtimeInputs = [
            pkgs.coreutils
            vagrant
          ];
          text = ''
            if [ ! -f flake.nix ]; then
              echo "redteam-matrix: must be run from the xtcp2 repo root" >&2
              exit 2
            fi
            scenarios=(
              redteam-rt-1-1
              redteam-rt-1-2
              redteam-rt-1-5
              redteam-rt-1-6
              redteam-rt-9-1
              redteam-rt-11-1
              redteam-rt-2-1
              redteam-rt-2-2
              redteam-rt-2-3
              redteam-rt-2-4
              redteam-rt-2-5
              redteam-rt-2-8
              redteam-rt-9-3
              redteam-rt-3-1
              redteam-rt-3-2
              redteam-rt-3-3
              redteam-rt-3-4
              redteam-rt-3-5
              redteam-rt-3-6
              redteam-rt-7-1
              redteam-rt-7-2
              redteam-rt-7-3
              redteam-rt-4-1
              redteam-rt-4-2
              redteam-rt-4-5
              redteam-rt-11-2
              redteam-rt-4-3
              redteam-rt-4-4
              redteam-rt-11-3
              redteam-rt-2-9
              redteam-rt-4-7
              redteam-rt-11-4
              redteam-rt-11-5
              redteam-rt-11-6
              redteam-rt-11-7
              redteam-rt-4-6
              redteam-rt-4-8
              redteam-rt-11-8
              redteam-rt-5-1
              redteam-rt-5-2
              redteam-rt-5-3
              redteam-rt-5-4
              redteam-rt-5-5
              redteam-rt-5-6
              redteam-rt-5-7
              redteam-rt-11-9
              redteam-rt-11-10
              redteam-rt-11-11
              redteam-rt-11-12
              redteam-rt-11-13
              redteam-rt-6-1
              redteam-rt-6-2
              redteam-rt-6-3
              redteam-rt-6-4
              redteam-rt-6-5
              redteam-rt-6-6
            )
            failed=0
            for s in "''${scenarios[@]}"; do
              echo "== nix run .#$s"
              if nix run ".#$s"; then
                echo "== $s: PASS"
              else
                echo "== $s: FAIL"
                failed=$((failed + 1))
              fi
            done
            echo "redteam-matrix: ''${#scenarios[@]} scenarios, $failed failed"
            [ "$failed" -eq 0 ]
          '';
        }
      }/bin/redteam-matrix";
    };
    redteam-destroy = {
      type = "app";
      program = "${
        pkgs.writeShellApplication {
          name = "redteam-destroy";
          runtimeInputs = [
            pkgs.coreutils
            vagrant
          ];
          text = ''
            if [ ! -f flake.nix ]; then
              echo "redteam-destroy: must be run from the xtcp2 repo root" >&2
              exit 2
            fi
            export VAGRANT_CWD="$PWD/vagrant"
            export VAGRANT_HOME="$VAGRANT_CWD/.gen/.vagrant.d"
            ( cd "$VAGRANT_CWD" && vagrant destroy -f )
          '';
        }
      }/bin/redteam-destroy";
    };
    redteam-status = {
      type = "app";
      program = "${
        pkgs.writeShellApplication {
          name = "redteam-status";
          runtimeInputs = [
            vagrant
          ];
          text = ''
            if [ ! -f flake.nix ]; then
              echo "redteam-status: must be run from the xtcp2 repo root" >&2
              exit 2
            fi
            export VAGRANT_CWD="$PWD/vagrant"
            export VAGRANT_HOME="$VAGRANT_CWD/.gen/.vagrant.d"
            ( cd "$VAGRANT_CWD" && vagrant status )
          '';
        }
      }/bin/redteam-status";
    };
    redteam-lint = {
      type = "app";
      program = "${redteamLint}/bin/redteam-lint";
    };
    redteam-lib-test = {
      type = "app";
      program = "${redteamLibTest}/bin/redteam-lib-test";
    };
  };

  checks = {
    redteam-lint = pkgs.runCommand "redteam-lint-check" { } ''
      ${redteamLint}/bin/redteam-lint
      touch $out
    '';
    redteam-lib-test = pkgs.runCommand "redteam-lib-test-check" { } ''
      ${redteamLibTest}/bin/redteam-lib-test
      touch $out
    '';
  };
}
