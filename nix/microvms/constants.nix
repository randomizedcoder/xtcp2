# nix/microvms/constants.nix
#
# Architecture and VM-runtime constants.
#
# To add a new architecture later: append to `supportedArchs` and add a matching
# entry to `architectures`. The rest of the microvm/ tree consumes this purely
# data-driven.
#
{
  # v1: x86_64-linux only. io_uring (kernel 6.0+) and netlink work on all three
  # arches; adding aarch64/riscv64 is one line here + an architectures entry.
  supportedArchs = [ "x86_64" ];

  # Polling cadence used by lifecycle scripts (seconds between probes)
  pollInterval = 2;

  # Host image behind /var/lib/docker in every clickhouse-pipeline flavor. It
  # outlives the VM, so a later boot reuses its topic and ClickHouse tables
  # unless the runner deletes it first.
  clickPipeDockerImg = "/tmp/xtcp2-microvm-clickhouse-pipeline-docker.img";
  natsPipeDockerImg = "/tmp/xtcp2-microvm-nats-pipeline-docker.img";

  architectures = {
    x86_64 = {
      hostname = "xtcp2-vm-x86_64";
      qemuMachine = "pc";
      qemuCpu = null; # null => microvm.nix selects -enable-kvm -cpu host
      useKvm = true;
      mem = 1024;
      # memVector is used by the "vector" flavor of the microvm. Vector
      # (~120 MB RSS) plus the in-VM S3 server (~80 MB, measured with MinIO
      # before the switch to Garage) plus the Arrow/parquet working set
      # require headroom above the 1 GiB baseline.
      #
      # Avoid exactly 2048 — microvm.nix #171: QEMU hangs at boot when memory
      # is exactly 2 GiB. 2304 (2.25 GiB) sidesteps that and leaves slack.
      memVector = 2304;
      # memTcpStress is used by sink="tcp-stress". The flavor runs
      # dockerd + N container instances of oci-xtcp2-tcp-stress + xtcp2
      # + an in-VM Prometheus server scraping xtcp2's /metrics. With
      # 20 containers + Prometheus's ~150 MiB RSS + 12h of TSDB working
      # set, 3072 MiB leaves clear headroom for a long-running session.
      memTcpStress = 3072;
      # memSoak is used by sink="soak". The flavor runs nsTest (which holds
      # ~200 namespaces × ~100 persistent connections — anon-rss grows to
      # ~320 MiB) alongside tcp_server/tcp_client and xtcp2. At the 1024 MiB
      # baseline the kernel OOM-killer repeatedly kills nsTest (~6×/min),
      # degrading the intended sustained churn. 3072 MiB leaves clear headroom
      # for nsTest + the tcp population + xtcp2 over a multi-hour soak.
      memSoak = 3072;
      # memClickPipe is used by sink="clickhouse-pipeline". ClickHouse
      # 25.x easily consumes 2 GiB just to handle the kafka-engine
      # consume + parse + materialize-view path during a soak. With
      # 3 GiB total (the tcp-stress budget) ClickHouse gets OOM-killed
      # within a few minutes. 6144 MiB gives headroom for: ClickHouse
      # (~2.5 GiB peak), Redpanda (~700 MiB), dockerd (~150 MiB),
      # xtcp2 (~150 MiB), and the kernel/page cache.
      memClickPipe = 6144;
      # memClickPipeParquet is used by sink="clickhouse-pipeline-parquet"
      # (mixed flavor). Adds to memClickPipe's footprint:
      #   * a SECOND xtcp2 instance (~500 MiB; tracks the same ns set
      #     as the primary independently)
      #   * Garage server + bucket data (~300 MiB for the 2h soak's
      #     8 k×60 KiB working set; grows with time)
      # Iterations:
      #   * 6144 MiB / 3500m CH:  222 OOMs / 2 h
      #   * 12288 MiB / 8000m CH: 668 OOMs / 30 min
      #   * 16384 MiB / 12000m CH: 903 OOMs / 30 min — every bump just
      #     raised the cap and the workload grew with it. Root cause
      #     wasn't headroom but ClickHouse's OWN observability tables:
      #     system.latency_log / metric_log / asynchronous_metric_log
      #     background merges trip the per-server cap before the kafka
      #     MV gets a chance. Disabled via
      #     build/containers/clickhouse/config.d/disable_chatty_logs.xml
      #     mounted by mkVm.nix; OOMs dropped to single digits.
      # With the chatty-logs disable in place, 16384/12000m is generous
      # but cheap insurance.
      memClickPipeParquet = 16384;
      # memClickPipeStress is used by sink="clickhouse-pipeline-stress": the
      # full end-to-end integration stress test = the clickhouse-pipeline
      # stack (ClickHouse + Redpanda + dockerd + xtcp2) PLUS the tcp-stress
      # load containers (20 × 250 sockets ≈ 10k sockets). memClickPipe's
      # 6144 MiB covers the pipeline; the load containers add ~1.5 GiB, so
      # 8192 MiB leaves headroom for a 24h run.
      #
      # NOTE: the ClickHouse ingestion ceiling seen under load (~19-21k rows)
      # is NOT a memory/OOM issue (kafka consumer reports 0 exceptions, and
      # raising the CH cap to 14000m did not move the ceiling). It is the
      # documented ClickHouse↔Kafka consumer rebalance loop — see
      # kafka_client_tuning.xml. So this stays at the modest 8192 MiB; a
      # bigger heap would only slow MV inserts and make the rebalance loop
      # more likely.
      memClickPipeStress = 8192;
      # memS3ParquetStress is used by sink="s3parquet-stress": the parquet→S3
      # upload path (xtcp2 → in-VM Garage) under the SAME tcp-stress load as
      # clickhouse-pipeline-stress (20 × 250 sockets), but WITHOUT ClickHouse /
      # Redpanda / JVM. Footprint = dockerd + 20 load containers (~1.5 GiB) +
      # the S3 server (~300 MiB, measured with MinIO before the switch to
      # Garage; its data lives on a dedicated disk, not RAM) +
      # xtcp2 with 64 MiB parquet write buffers (~300 MiB) + kernel/page cache.
      # 6144 MiB leaves clear headroom for a 24h run; bump if xtcp2 or the load
      # containers OOM.
      memS3ParquetStress = 6144;
      # memDiscoveryBench is used by sink="discovery-bench". The grid sweep
      # spawns up to a few thousand `sleep infinity` processes per cell (cheap,
      # shared libc pages) plus the created namespaces; 4096 MiB leaves clear
      # headroom for the largest (pids=3000) cell and the page cache.
      memDiscoveryBench = 4096;
      # sink="socket-scale": up to 500k TCP sockets at once (~2 KiB of kernel
      # memory each) plus xtcp2 decoding a 200k-record poll. 4 vCPUs so the
      # fill, hping3 and xtcp2 don't serialize on one another.
      memSocketScale = 8192;
      vcpuSocketScale = 4;
      vcpu = 2;
      serialPort = 12055;
      virtioPort = 12056;
      # The two VMs of lacp-pair-capture (link-write-path.md Tier 2) run at
      # the same time, so they cannot share one identity. A, the driven VM,
      # keeps the ports above and only renames itself, since its hostname
      # names its QMP socket and the two sockets share a directory. B, the
      # static partner, needs ports of its own: nothing attaches to its
      # serial console, but qemu still binds it, and two qemus cannot bind
      # one port.
      lacpA = {
        hostname = "xtcp2-lacp-a-x86_64";
      };
      lacpB = {
        hostname = "xtcp2-lacp-b-x86_64";
        serialPort = 12057;
        virtioPort = 12058;
      };
      # The nl_mon capture workbench (sink "nlcap-workbench",
      # docs/netlink/coverage-status.md "Workbench and generated rows") is
      # kept up for hours and driven over ssh while other sessions boot their
      # VMs, so it has an identity and ports of its own: nothing it binds may
      # be a port another flavor's qemu wants. sshPort is the hostfwd, bound
      # to 127.0.0.1 only.
      nlcapWs = {
        hostname = "xtcp2-nlcap-ws-x86_64";
        serialPort = 12059;
        virtioPort = 12060;
        sshPort = 12061;
        # Rows run N at a time (`batch -j N`), each its own tcpdump; more
        # vCPUs is more rows a second. 2304, not 2048: microvm.nix #171.
        vcpu = 6;
        mem = 2304;
      };
      promPort = 9088;
      grpcPort = 8889;
    };
  };
}
