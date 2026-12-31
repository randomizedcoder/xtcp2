# Compare the standalone TCP dump patch on the kernel used by socket-scale.
{
  pkgs,
  binaries,
  kernelPackages ? pkgs.linuxPackages_latest,
}:
let
  inherit (pkgs) lib;
  patch = ../../kernel/inet-diag-all-netns/experiments/reuse-dump-arrays-stock.patch;
  bench = pkgs.runCommandCC "inet-diag-stock-client" { } ''
    mkdir -p "$out/bin"
    $CC -O2 -Wall -Wextra -Werror -o "$out/bin/diag-bench" ${../kernel/inet-diag-bench/diag_bench.c}
  '';
  scale = pkgs.writeShellApplication {
    name = "socket-scale";
    runtimeInputs = with pkgs; [
      binaries.sockfill
      iproute2
      coreutils
      gnugrep
      gawk
      procps
    ];
    text = builtins.readFile ../microvms/scripts/socket-scale-run.sh;
  };
  node = patched: { config, ... }: {
    boot.kernelPackages = lib.mkForce kernelPackages;
    boot.kernelPatches = lib.optional patched {
      name = "tcp-diag-reuse";
      inherit patch;
    };
    environment.etc."diag-test-kernel".text = ''
      kernel=${config.boot.kernelPackages.kernel}
      config=${config.boot.kernelPackages.kernel.configfile}
      patch=${if patched then builtins.hashFile "sha256" patch else "none"}
    '';
    environment.etc."inet_diag_stock_workload.py".source = ./inet_diag_stock_workload.py;
    boot.kernelModules = [
      "tcp_diag"
      "tcp_bbr"
    ];
    virtualisation.cores = 2;
    virtualisation.memorySize = 8192;
    environment.systemPackages = [
      scale
      bench
      binaries.sockfill
      pkgs.python3
      pkgs.iproute2
    ];
  };
in
pkgs.testers.runNixOSTest {
  name = "inet-diag-stock-reuse";
  nodes.stock = node false;
  nodes.reuse = node true;
  testScript = ''
    import json
    import statistics

    results = {}
    configs = {}
    kernels = {}
    for machine in (stock, reuse):
        machine.start()
        machine.wait_for_unit("multi-user.target")
        meta = machine.succeed("cat /etc/diag-test-kernel; uname -r; sha256sum $(sed -n 's/^config=//p' /etc/diag-test-kernel)")
        configs[machine.name] = meta.splitlines()[-1].split()[0]
        kernels[machine.name] = meta.splitlines()[0]
        scale_log = machine.succeed("SOCKSCALE_PHASES=walk socket-scale", timeout=1200)
        assert "SOCKSCALE_OVERALL_PASS" in scale_log, scale_log
        dump_log = machine.succeed("python3 /etc/inet_diag_stock_workload.py", timeout=300)
        directory = driver.out_dir / machine.name
        directory.mkdir()
        (directory / "kernel.txt").write_text(meta)
        (directory / "walk.log").write_text(scale_log)
        (directory / "dumps.jsonl").write_text(dump_log)
        results[machine.name] = [json.loads(line) for line in dump_log.splitlines()]
        machine.shutdown()

    assert configs["stock"] == configs["reuse"] and kernels["stock"] != kernels["reuse"]
    assert results["stock"] and [s["label"] for s in results["stock"]] == [s["label"] for s in results["reuse"]]
    lines = ["workload\tstock_cpu_us\treuse_cpu_us\tchange_percent"]
    for label in dict.fromkeys(s["label"] for s in results["stock"]):
        medians = [statistics.median(s["cpu_ns"] for s in results[arm] if s["label"] == label) / 1000
                   for arm in ("stock", "reuse")]
        a, b = medians
        lines.append(f"{label}\t{a:.2f}\t{b:.2f}\t{100 * (b / a - 1):+.1f}")
    summary = "\n".join(lines) + "\n"
    print(summary)
    (driver.out_dir / "comparison.tsv").write_text(summary)
  '';
}
