# nix/borrir/roots.nix
#
# What each borrIR run covers, as complete regexes for driver/check.py's
# load_units (re.match against the file path relative to the compile DB).
#
# iproute2: every tool directory of the tree — the finding families under
# docs/netlink/upstream all live in these. Left out: netem (host-side sample
# data, no netlink), man/, examples/ (bpf programs, not x86 C), testsuite/,
# and the uapi headers (only .c files enter the compile DB anyway).
#
# kernel: the netlink-facing subsystems the kernel findings were filed
# against (docs/netlink/upstream: bridge, net/sched, vxlan, l2tp, mptcp,
# ila, ipmr, neighbour/rtnetlink in net/core) plus the netlink core itself.
# net/bridge/netfilter/ and other subdirectories are out: the [^/]+ in the
# regex keeps the run one level deep, which is where every finding family
# lives. net/ipv4 is built whole (its .cmd files are needed for the ipmr
# pair) but only the ipmr* files are analyzed.
{
  iproute2 = {
    regex = "^(?:ip|tc|bridge|devlink|dcb|dpll|genl|lib|misc|netshaper|rdma|tipc|vdpa)/[^/]+\\.c$";
    # No generated C sources in an iproute2 build; the hook is kept for
    # parity with the harness.
    generatedRegex = "(^|/)__never-matches__/";
  };

  kernel = {
    regex =
      "^(?:net/netlink|net/core|net/sched|net/bridge|net/l2tp|net/mptcp|net/ipv6/ila|drivers/net/vxlan)/[^/]+\\.c$"
      + "|^net/ipv4/ipmr[a-z_]*\\.c$";
    # No generated C sources under the analysis roots (include/generated is
    # headers only).
    generatedRegex = "(^|/)__never-matches__/";
  };

  # The kernel directories the compile DB builds. TRAILING SLASHES ARE
  # LOAD-BEARING: `make net/core` on an existing directory is a no-op
  # ("Nothing to be done"), `make net/core/` descends and builds the
  # objects, which is what writes the .cmd files gen_compile_commands.py
  # reads. Order matters only for readability; the build itself is parallel.
  kernelBuildDirs = [
    "net/netlink/"
    "net/core/"
    "net/sched/"
    "net/bridge/"
    "net/l2tp/"
    "net/mptcp/"
    "net/ipv6/ila/"
    "drivers/net/vxlan/"
    "net/ipv4/"
  ];

  # Asserted present in .config after olddefconfig. A Kconfig dependency
  # silently turning one of these off would mean an empty analysis over that
  # root, so the compile DB build fails instead.
  kernelConfigSymbols = [
    "BRIDGE"
    "BRIDGE_VLAN_FILTERING"
    "VXLAN"
    "L2TP"
    "L2TP_V3"
    "L2TP_ETH"
    "MPTCP"
    "IPV6_ILA"
    "NET_SCHED"
    "NET_CLS"
    "NET_CLS_ACT"
    "IP_ADVANCED_ROUTER"
    "IP_MULTICAST"
    "IP_MULTIPLE_TABLES"
    "IPV6"
  ];
}
