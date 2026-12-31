# nix/microvms/netlink-capture.nix
#
# Guest-side mechanism for the four driven netlink microVM flavors:
# netlink-dump-capture, which records the decoder corpus, goip-parity,
# which records the ip/goip/ip triples the parity comparator reads,
# link-write-capture, which records bond and LACP readback state off a
# topology in which LACP actually negotiates (docs/netlink/link-write-path.md),
# and lacp-a, which records the same readback over virtio-net ports with the
# partner in a second VM (Tier 2 of the same document).
#
# This exports ONE thing: `xtcp2-nlcap`, a helper installed on the guest's
# PATH (with `xtcp2-nl-mcdump`, `xtcp2-nl-ipmon`, `xtcp2-nl-brmon`,
# `xtcp2-nl-brmon-ws`, `xtcp2-nl-tcmon`, `xtcp2-nl-xfrmmon`, `xtcp2-nl-espinudp`, `xtcp2-nl-ra`, `xtcp2-nl-tcp`,
# `xtcp2-nl-mrt`, `xtcp2-nl-ioam` and `xtcp2-nl-mptcp`, below, on its own PATH)
# and invoked one subcommand at a time by a host driver
# (nix/microvms/scripts/capture-netlink-dumps.exp, goip-parity.exp,
# capture-link-writes.exp and capture-lacp-pair.exp) over the serial console.
#
# The nlcap-workbench flavor drives the same helper over ssh instead, by store
# path, from a JSON Lines rows file: nix/microvms/workbench/nlcap_batch.py runs
# each row in its own namespace through `ns-add`, `write` and `capio`
# (docs/netlink/coverage-status.md, "Workbench and generated rows").
#
# Both flavors capture the same way, from the same namespace topology, and
# that is deliberate rather than incidental: D_control - the diff between the
# two `ip` sides that the comparator subtracts - only means what it claims if
# the parity captures come off the topology the decoder fixtures came off.
# Two capture mechanisms would be two answers to "what was on the wire".
#
# KEEP MOVING FORWARD: UPDATE flake.lock, RECAPTURE ON NEW VERSIONS
#
# Keep updating flake.lock, and keep moving the guest's Linux kernel and
# iproute2 forward. The captures will come from different versions over
# time, and that is fine: pkg/xtcpnl/testdata/ is already split by kernel
# version (4_19_319 ... 7_3_0), and a new version gets its own directory
# rather than replacing an old one. What matters is not one fixed version.
# It is that every pcap holds the exact netlink messages a real kernel and a
# real `ip` exchanged, so a parser test can check every byte of them.
#
# These captures are the base the stronger tests are built on. Each one
# backs table-driven unit tests: positive, negative, boundary and corner
# rows, each with a description and its expected outcome. Real bytes catch
# what hand-built ones miss. Testing against them has already found one
# iproute2 bug (`ip` reads the u16 IFLA_BOND_SLAVE_AD_PARTNER_OPER_PORT_STATE
# as a u8; docs/netlink/upstream/iproute2-bond-partner-state-width.md), and
# careful tests over newer captures may well find another. So treat a
# version bump as a chance to recapture and retest, not as a chore.
#
# WHY THE SPLIT IS THIS WAY ROUND
#
# The retired nlmon-capture oneshot (V401) put the whole capture sequence in
# a systemd service baked into the VM. That was the right shape for a
# fire-and-forget event capture, and the wrong shape here, for two reasons:
#
#   - Changing the sequence means rebuilding the VM. A capture set is
#     something you iterate on - "does `ip link show dev lo` dump or
#     single-get?" is answered by trying it - and a rebuild per attempt makes
#     that a chore rather than a question.
#   - A baked-in script cannot be told to stop. The host knows things the
#     guest does not: which fixtures already exist, whether the previous
#     capture cleared its floor, whether the operator asked for the advisory
#     set. Policy belongs where that knowledge is.
#
# So: MECHANISM here, POLICY in the driver. This file knows how to create a
# namespace, run a capture with a floor, and write a sidecar. It does not know
# which captures exist or in what order, and it deliberately holds no list of
# them.
#
# NO SLEEPS, ANYWHERE
#
# Every wait in here is a poll for the condition that actually matters. The
# capture window in particular is opened by waiting for tcpdump to print
# `listening on` to stderr, which it does once the packet socket is bound -
# not by the `WARMUP=3` guess the older scripts use. That guess is why a
# capture could silently miss its first phase, and sleep-based synchronization
# is the recorded root cause of several intermittent failures elsewhere in
# this repo's suite.
#
# THE STOP SIDE NEEDS A WAIT, AND THE REASON IS NOT WHAT IT LOOKS LIKE
#
# This file previously argued that no wait was needed: `ip <object> show`
# returns only after reading NLMSG_DONE, nlmon mirrors in the same delivery
# path, so once the generator exits everything it provoked is already in
# tcpdump's hands. Every step of that is true about the KERNEL and it is still
# the wrong conclusion, because it stops one layer too early. Measured in the
# guest, the captures came back like this:
#
#     0 packets captured
#     3 packets received by filter
#     0 packets dropped by kernel
#
# The tap delivered all three datagrams and the packet socket counted them.
# What had not happened was tcpdump READING them: libpcap here is built with
# TPACKET_V3 (`libpcap version 1.10.6 ... with TPACKET_V3`), whose ring hands a
# block to userspace only once the block is full or its retire timeout expires,
# and tcpdump sets that timeout to 1000 ms. So a low-rate capture is invisible
# to tcpdump for up to a second, `-U` does not help because the packets have
# not reached tcpdump at all yet, and SIGINT breaks the loop before any of them
# are written. 16 of 18 captures came back empty; the 2 that passed were the
# ones where the retire happened to land before the signal. This is also what
# the older host script's `sleep 1` / `sleep 2` was silently covering for.
#
# Two changes, because they fix different halves:
#
#   - `--immediate-mode` on the capture, which turns off the block-retire delay
#     so a datagram is readable when it is delivered. On its own this made five
#     consecutive runs of the same capture return 3 datagrams each.
#   - A STOP SENTINEL, so the window closes on evidence rather than on
#     immediate-mode being fast enough. After the generator exits we emit a
#     NETLINK_SOCK_DIAG datagram (`ss -x`) and poll the capture file until it
#     appears. The ring is FIFO, so the sentinel being written proves every
#     datagram ahead of it has been written too - which is the actual property
#     wanted, and one no amount of waiting can assert.
#
# WHY `ss -x` IS THE SENTINEL
#
# It has to be tapped, countable on its own, removable from the fixture, and
# silent on NETLINK_ROUTE. `netlink_filter_tap()` whitelists NETLINK_SOCK_DIAG,
# so it is mirrored; it lands with sll_protocol 4, so `ether[14:2]==4` counts
# it and the fixture filter `ether[14:2]==<proto>` drops it without a second
# pass. <proto> is the row's netlink protocol: 0 for NETLINK_ROUTE unless the
# row passes `--proto` (see PROTOCOLS below), and never 4.
# The fourth requirement is the one that decided WHICH ss: measured alone in a
# namespace, `ss -x` emits `total=2 proto0=0 proto4=2`, while `ss -a` emits 4
# NETLINK_ROUTE datagrams of its own because it resolves interface names. A
# sentinel that adds rtnetlink traffic to a fixture whose whole purpose is to
# contain one transaction is not a sentinel, it is pollution.
#
# THE RING HAS EIGHT FRAMES, AND A BURST CAN OUTRUN IT
#
# The sentinel proves every datagram the tap DELIVERED is in the file. It
# cannot prove the packet socket kept them, and with tcpdump's defaults it
# does not always. `--immediate-mode` makes libpcap 1.10 use TPACKET_V2
# rather than V3 (pcap-linux.c, "if the user has requested immediate mode,
# we don't use TPACKET_V3"), and for a link type that is not Ethernet, as
# DLT_NETLINK is not, V2 sizes every frame by the snaplen: 262144 bytes plus
# the header, one datagram per frame however small. tcpdump's default 2 MiB
# buffer is then a ring of EIGHT frames. tcpdump writes and flushes each
# packet (-U), so a generator that gets eight datagrams ahead of it loses
# the rest to the kernel. Measured in the goip-parity guest, `ip addr restore`
# (one link dump, then 16 writes and acks in about 200 us) came back
#
#     19 packets captured
#     22 packets received by filter
#     3 packets dropped by kernel
#
# with `ip`'s exit status 0: the last writes were sent and acked, and the
# fixture held the first five of eight. 1 of 90 such captures did this.
#
# Two changes, again for two halves:
#
#   - `-B 32768`, a 32 MiB buffer, which is 128 frames. Each ~256 KiB frame
#     takes a 512 KiB block, so the ring maps 64 MiB; one tcpdump runs at a
#     time. The snaplen stays, so no datagram can be truncated.
#   - The drop count is read back. tcpdump prints it on exit, and a capture
#     that dropped anything, or whose count cannot be read, is discarded as
#     NLCAP_CAP_DROPPED rather than kept. libpcap shrinks the ring and retries
#     on ENOMEM without saying so, so the buffer alone is not a guarantee.
#
{ pkgs }:

let
  # xtcp2-nl-mcdump <inet|inet6|unspec> <multicast|anycast>
  #
  # One RTM_GETMULTICAST or RTM_GETANYCAST dump, for the addr-mcdump
  # captures (docs/netlink/addr-write-path.md, table 6). Those are the only
  # replies that carry IFA_MULTICAST, IFA_ANYCAST and IFA_MC_USERS, and the
  # pinned `ip` never asks for them: `ip maddr` reads /proc until iproute2
  # b8cdda55, which is first released in v7.3.0 (after this pin), and
  # nothing in iproute2 sends RTM_GETANYCAST. So this sends the request
  # itself, the way
  # rtnl_mcaddrdump_req (lib/libnetlink.c:338) builds it: an nlmsghdr with
  # NLM_F_REQUEST | NLM_F_DUMP and a zeroed ifaddrmsg naming the family.
  #
  # What is captured is the kernel's reply, off nlmon0; this request is the
  # only byte string the fixture owes to us. stdout is one `<type> <count>`
  # line per message type, which `capio` keeps as the row's sidecar. A
  # NLMSG_ERROR answer is printed with its errno and exits 1.
  mcdump = pkgs.writers.writePython3Bin "xtcp2-nl-mcdump" { } ''
    import os
    import socket
    import struct
    import sys

    NETLINK_ROUTE = 0
    NLMSG_ERROR = 2
    NLMSG_DONE = 3
    NLM_F_REQUEST = 0x1
    NLM_F_DUMP = 0x300
    RTM_GETMULTICAST = 58
    RTM_GETANYCAST = 62

    FAMILIES = {"unspec": 0, "inet": socket.AF_INET, "inet6": socket.AF_INET6}
    KINDS = {"multicast": RTM_GETMULTICAST, "anycast": RTM_GETANYCAST}
    NAMES = {
        NLMSG_ERROR: "NLMSG_ERROR",
        NLMSG_DONE: "NLMSG_DONE",
        RTM_GETMULTICAST: "RTM_GETMULTICAST",
        RTM_GETANYCAST: "RTM_GETANYCAST",
    }


    def main():
        if len(sys.argv) != 3 or sys.argv[1] not in FAMILIES \
                or sys.argv[2] not in KINDS:
            sys.exit("usage: xtcp2-nl-mcdump <inet|inet6|unspec> "
                     "<multicast|anycast>")
        family = FAMILIES[sys.argv[1]]
        msg_type = KINDS[sys.argv[2]]

        s = socket.socket(socket.AF_NETLINK, socket.SOCK_RAW, NETLINK_ROUTE)
        s.bind((0, 0))
        seq = 1
        ifaddrmsg = struct.pack("=BBBBI", family, 0, 0, 0, 0)
        hdr = struct.pack("=IHHII", 16 + len(ifaddrmsg), msg_type,
                          NLM_F_REQUEST | NLM_F_DUMP, seq, os.getpid())
        s.send(hdr + ifaddrmsg)

        counts = {}
        done = False
        while not done:
            buf = s.recv(65536)
            off = 0
            while off + 16 <= len(buf):
                mlen, mtype, _flags, mseq, _pid = struct.unpack_from(
                    "=IHHII", buf, off)
                if mlen < 16 or mseq != seq:
                    break
                name = NAMES.get(mtype, str(mtype))
                counts[name] = counts.get(name, 0) + 1
                if mtype == NLMSG_ERROR:
                    (errno,) = struct.unpack_from("=i", buf, off + 16)
                    print("NLMSG_ERROR %d" % errno)
                    sys.exit(1)
                if mtype == NLMSG_DONE:
                    done = True
                    break
                off += (mlen + 3) & ~3
            if off + 16 > len(buf) and not buf:
                break
        for name in sorted(counts):
            print("%s %d" % (name, counts[name]))


    main()
  '';

  # xtcp2-nl-ipmon <canary-dev> <ip-args> <trigger> <until-ERE>...
  #
  # `ip <ip-args>` (a `monitor maddress acaddress`) in the background while
  # <trigger> runs, for the addr-monitor captures (A1-T02;
  # docs/netlink/addr-write-path.md). `ip monitor` is the only `ip` that
  # prints an RTM_NEWMULTICAST or RTM_NEWANYCAST message: accept_msg hands
  # them to print_addrinfo (ip/ipmonitor.c:156-160), so its stdout is the
  # oracle for `mcast ADDR` and `any ADDR`.
  #
  # Ready means subscribed, and that cannot be read off /proc/net/netlink:
  # RTNLGRP_IPV4_MCADDR, IPV6_MCADDR and IPV6_ACADDR are groups 37-39, past
  # the 32 bits its Groups column shows. So a canary group, 224.0.0.250 on
  # <canary-dev>, is joined until the monitor prints it, and left and joined
  # again if it does not within a second. Its events stay in the output; the
  # golden test pairs every notification with every block either way.
  #
  # Then <trigger> runs with `sh -c`, and the monitor is stopped once its
  # output matches every <until-ERE>. ip fflushes after each message
  # (lib/libnetlink.c:1278), so a line in the file is a message read.
  # SIGTERM, not SIGINT: a non-interactive shell starts a background job
  # with SIGINT ignored. stdout is the monitor's output; a timeout is
  # reported on stderr and exits 1.
  ipmon = pkgs.writeShellApplication {
    name = "xtcp2-nl-ipmon";
    runtimeInputs = with pkgs; [
      coreutils
      gnugrep
      iproute2
    ];
    text = ''
      [ $# -ge 4 ] || {
        echo "usage: xtcp2-nl-ipmon <canary-dev> <ip-args> <trigger> <until-ERE>..." >&2
        exit 2
      }
      # NLCAP_IP_BIN: a directory whose `ip` runs instead of the iproute2
      # in runtimeInputs, which writeShellApplication put first on PATH
      # (EC0-T01, docs/netlink/goip-parity-events.md). The workbench's
      # `batch --ip` sets it, so a row's monitor, its canary join and its
      # trigger can run at two iproute2 versions in one guest.
      if [ -n "''${NLCAP_IP_BIN:-}" ]; then
        [ -x "$NLCAP_IP_BIN/ip" ] || {
          echo "xtcp2-nl-ipmon: NLCAP_IP_BIN: no ip in $NLCAP_IP_BIN" >&2
          exit 2
        }
        PATH="$NLCAP_IP_BIN:$PATH"
      fi
      # NLCAP_MON_BIN: a directory whose `ip` runs the MONITOR alone, the
      # canary join, the trigger and the rest of the row keeping the PATH
      # above (EG1-T01, docs/netlink/goip-parity-events.md). The parity
      # harness's goip side needs the split, and it is forced by goip
      # itself: goip's write verbs are dry runs that build the request and
      # write it to GOIP_WRITE_OUT without sending it (internal/goip's
      # usage), so a canary join or a trigger through goip would change
      # nothing and the row would fail its own canary. Unset, the monitor
      # runs NLCAP_IP_BIN's `ip` when set (the workbench's whole-row
      # version discipline, exactly as before) and the helper's own
      # iproute2 otherwise.
      mon_ip=""
      if [ -n "''${NLCAP_MON_BIN:-}" ]; then
        [ -x "$NLCAP_MON_BIN/ip" ] || {
          echo "xtcp2-nl-ipmon: NLCAP_MON_BIN: no ip in $NLCAP_MON_BIN" >&2
          exit 2
        }
        mon_ip="$NLCAP_MON_BIN/ip"
      elif [ -n "''${NLCAP_IP_BIN:-}" ]; then
        mon_ip="$NLCAP_IP_BIN/ip"
      fi
      canary_dev=$1
      read -ra ip_args <<<"$2"
      trigger=$3
      shift 3

      out=$(mktemp)
      trap 'rm -f "$out"' EXIT
      if [ -n "$mon_ip" ]; then
        "$mon_ip" "''${ip_args[@]}" >"$out" 2>/dev/null &
      else
        ip "''${ip_args[@]}" >"$out" 2>/dev/null &
      fi
      mpid=$!

      # wait_match <ERE> <tenths>: poll the monitor's output.
      wait_match() {
        local i
        for ((i = 0; i < $2 * 2; i++)); do
          grep -Eq -- "$1" "$out" && return 0
          sleep 0.05
        done
        return 1
      }

      canary=224.0.0.250
      ready=0
      for _ in 1 2 3 4 5 6 7 8 9 10; do
        ip addr add "$canary/32" dev "$canary_dev" autojoin
        if wait_match "mcast $canary " 10; then
          ready=1
          break
        fi
        ip addr del "$canary/32" dev "$canary_dev"
      done

      rc=0
      if [ "$ready" -ne 1 ]; then
        echo "xtcp2-nl-ipmon: the monitor never printed the canary" >&2
        rc=1
      else
        sh -c "$trigger" || rc=1
        for re in "$@"; do
          if ! wait_match "$re" 100; then
            echo "xtcp2-nl-ipmon: no match for $re" >&2
            rc=1
          fi
        done
      fi

      kill -TERM "$mpid" 2>/dev/null || true
      wait "$mpid" 2>/dev/null || true
      cat "$out"
      exit "$rc"
    '';
  };

  # xtcp2-nl-xfrmmon <ip-args> <trigger> <until-ERE>...
  #
  # `ip <ip-args>` (an `xfrm monitor ...`) in the background while
  # <trigger> runs, for the XFRM event rows (C3-T02;
  # docs/netlink/goip-parity-gaps.md), as xtcp2-nl-ipmon is for
  # `ip monitor`.
  #
  # Unlike rtnetlink's address groups, every XFRMNLGRP_* group is below 32,
  # so subscribed can be read off /proc/net/netlink, no canary needed: ready
  # is a NETLINK_XFRM (6) socket with a nonzero Groups column. The kernel's
  # own XFRM socket has none, and a row's namespace is fresh, so the only
  # subscriber is the monitor. NLCAP_PROC_NETLINK points the read at a file
  # for the hermetic check.
  #
  # Then <trigger> runs with `bash -c` (bash, for /dev/udp), and the monitor
  # is stopped with SIGTERM once its output matches every <until-ERE>, each
  # within 10 s. stdout is the monitor's output; a monitor that never
  # subscribes, a failed trigger or a timeout is reported on stderr and
  # exits 1; a usage error exits 2.
  xfrmmon = pkgs.writeShellApplication {
    name = "xtcp2-nl-xfrmmon";
    runtimeInputs = with pkgs; [
      bash
      coreutils
      gawk
      gnugrep
      iproute2
    ];
    text = ''
      [ $# -ge 3 ] || {
        echo "usage: xtcp2-nl-xfrmmon <ip-args> <trigger> <until-ERE>..." >&2
        exit 2
      }
      # NLCAP_IP_BIN: as xtcp2-nl-ipmon's (EC0-T01,
      # docs/netlink/goip-parity-events.md) — the monitor and the
      # trigger's own `ip` both resolve from it.
      if [ -n "''${NLCAP_IP_BIN:-}" ]; then
        [ -x "$NLCAP_IP_BIN/ip" ] || {
          echo "xtcp2-nl-xfrmmon: NLCAP_IP_BIN: no ip in $NLCAP_IP_BIN" >&2
          exit 2
        }
        PATH="$NLCAP_IP_BIN:$PATH"
      fi
      read -ra ip_args <<<"$1"
      trigger=$2
      shift 2
      proc=''${NLCAP_PROC_NETLINK:-/proc/net/netlink}

      out=$(mktemp)
      trap 'rm -f "$out"' EXIT
      ip "''${ip_args[@]}" >"$out" 2>&1 &
      mpid=$!

      # wait_match <ERE> <tenths>: poll the monitor's output.
      wait_match() {
        local i
        for ((i = 0; i < $2 * 2; i++)); do
          grep -Eq -- "$1" "$out" && return 0
          sleep 0.05
        done
        return 1
      }

      ready=0
      for _ in $(seq 1 100); do
        if awk '$2 == 6 && $4 != "00000000" { found = 1 } END { exit !found }' "$proc"; then
          ready=1
          break
        fi
        kill -0 "$mpid" 2>/dev/null || break
        sleep 0.05
      done

      rc=0
      if [ "$ready" -ne 1 ]; then
        echo "xtcp2-nl-xfrmmon: the monitor never subscribed" >&2
        rc=1
      else
        bash -c "$trigger" || rc=1
        for re in "$@"; do
          if ! wait_match "$re" 100; then
            echo "xtcp2-nl-xfrmmon: no match for $re" >&2
            rc=1
          fi
        done
      fi

      kill -TERM "$mpid" 2>/dev/null || true
      wait "$mpid" 2>/dev/null || true
      cat "$out"
      exit "$rc"
    '';
  };

  # xtcp2-nl-tcmon <tc-args> <trigger> [until-ERE...]
  #
  # `tc <tc-args>` (a `monitor`, with any global options ahead of it) in the
  # background while <trigger> runs, for the tcmonitor workbench rows
  # (docs/netlink/gotc-status.md, 14C), as xtcp2-nl-xfrmmon is for
  # `ip xfrm monitor`.
  #
  # Ready means listening, not only subscribed. tc_monitor.c binds
  # RTNLGRP_TC, group 4, then runs ll_init_map's link dump on that same
  # socket before rtnl_listen, and rtnl_dump_filter drops whatever is not
  # the dump's, so an event the trigger raises during the dump is lost while
  # the until-EREs can still match on later ones. So ready is all of:
  #   - a NETLINK_ROUTE (0) socket in /proc/net/netlink whose Groups column
  #     has bit 0x8 (a row's namespace is fresh, so it is the monitor's),
  #   - with its Dump column 0 (no dump running) and Rmem 0 (nothing queued,
  #     the dump's NLMSG_DONE included, as no TC event comes before the
  #     trigger),
  #   - and a thread of the monitor blocked in recvmsg(2): tc's dump reads
  #     only while a part is queued or the dump runs, and makes no recvmsg
  #     before its dump request, so the three together are rtnl_listen.
  # NLCAP_PROC_NETLINK points the socket read at a file, NLCAP_PROC the
  # /proc/<pid>/task/*/syscall reads at a tree, NLCAP_RECVMSG_NR names
  # recvmsg's number (else x86_64's or aarch64's), and NLCAP_TC the monitor
  # at another binary, for the hermetic check (nix/checks/nlcap-tcmon.nix).
  #
  # Then <trigger> runs with `bash -c`, its output kept apart and shown only
  # if it fails, and the monitor is stopped with SIGTERM once its stdout or
  # stderr matches every <until-ERE>, each within 10 s; with none, once it
  # ends by itself or 10 s pass. A monitor that ends by itself (tc's rtnl_listen failing: `Truncated message`, exit 2) stops
  # the wait, and its exit status is the helper's. stdout is the monitor's
  # stdout, stderr the monitor's stderr then the helper's own complaints.
  # A monitor that never subscribes or never finishes its dump, a failed
  # trigger or a timeout exits 1; a usage error exits 2.
  mkMonHelper =
    {
      name,
      tool,
      toolEnv,
      argsName,
      sockMatch,
      sockPrelude ? "",
      sockAwkArgs ? "",
      sockBegin ? "",
    }:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = with pkgs; [
        bash
        coreutils
        gawk
        gnugrep
        iproute2
      ];
      text = ''
        [ $# -ge 2 ] || {
          echo "usage: ${name} ${argsName} <trigger> [until-ERE...]" >&2
          exit 2
        }
        read -ra tool_args <<<"$1"
        trigger=$2
        shift 2
        proc=''${NLCAP_PROC_NETLINK:-/proc/net/netlink}
        procdir=''${NLCAP_PROC:-/proc}
        tool=''${${toolEnv}:-${tool}}
        nr=''${NLCAP_RECVMSG_NR:-}
        if [ -z "$nr" ]; then
          case $(uname -m) in
            x86_64) nr=47 ;;
            aarch64) nr=212 ;;
            *)
              echo "${name}: no recvmsg number for $(uname -m); set NLCAP_RECVMSG_NR" >&2
              exit 2
              ;;
          esac
        fi

        out=$(mktemp)
        err=$(mktemp)
        tout=$(mktemp)
        trap 'rm -f "$out" "$err" "$tout"' EXIT
        "$tool" "''${tool_args[@]}" >"$out" 2>"$err" &
        mpid=$!

        # wait_match <ERE> <tenths>: poll the monitor's stdout and stderr,
        # giving up early once the monitor has ended.
        wait_match() {
          local i
          for ((i = 0; i < $2 * 2; i++)); do
            grep -Eq -- "$1" "$out" "$err" && return 0
            kill -0 "$mpid" 2>/dev/null || {
              grep -Eq -- "$1" "$out" "$err"
              return
            }
            sleep 0.05
          done
          return 1
        }

        ${sockPrelude}
        # sock_state: "listening" for the monitor's socket with no dump
        # running and nothing queued, "subscribed" for it otherwise, else
        # nothing. Columns: sk Eth Pid Groups Rmem Wmem Dump Locks Drops Inode.
        sock_state() {
          awk ${sockAwkArgs}'${sockBegin}${sockMatch} {
                 s = ($5 == 0 && $7 == 0) ? "listening" : "subscribed"
               }
               END { print s }' "$proc"
        }
        # in_recvmsg: a thread of the monitor is blocked in recvmsg(2).
        in_recvmsg() {
          local f n
          for f in "$procdir/$mpid"/task/*/syscall; do
            read -r n _ 2>/dev/null <"$f" || continue
            [ "$n" = "$nr" ] && return 0
          done
          return 1
        }

        ready=0
        subscribed=0
        for _ in $(seq 1 100); do
          case $(sock_state) in
            listening)
              subscribed=1
              if in_recvmsg; then
                ready=1
                break
              fi
              ;;
            subscribed) subscribed=1 ;;
          esac
          kill -0 "$mpid" 2>/dev/null || break
          sleep 0.05
        done

        rc=0
        complaints=()
        if [ "$ready" -ne 1 ]; then
          if kill -0 "$mpid" 2>/dev/null; then
            if [ "$subscribed" -eq 1 ]; then
              complaints+=("${name}: the monitor never finished its link dump")
            else
              complaints+=("${name}: the monitor never subscribed")
            fi
          fi
          rc=1
        else
          if ! bash -c "$trigger" >"$tout" 2>&1; then
            complaints+=("${name}: the trigger failed: $(cat "$tout")")
            rc=1
          fi
          for re in "$@"; do
            if ! wait_match "$re" 100; then
              complaints+=("${name}: no match for $re")
              rc=1
            fi
          done
          # With no ERE, the row expects the monitor to end by itself: give
          # it the same 10 s.
          if [ $# -eq 0 ]; then
            for _ in $(seq 1 200); do
              kill -0 "$mpid" 2>/dev/null || break
              sleep 0.05
            done
          fi
        fi

        if kill -0 "$mpid" 2>/dev/null; then
          kill -TERM "$mpid" 2>/dev/null || true
          wait "$mpid" 2>/dev/null || true
        else
          mrc=0
          wait "$mpid" || mrc=$?
          rc=$mrc
        fi
        cat "$out"
        cat "$err" >&2
        if [ ''${#complaints[@]} -gt 0 ]; then
          printf '%s\n' "''${complaints[@]}" >&2
          [ "$rc" -ne 0 ] || rc=1
        fi
        exit "$rc"
      '';
    };

  # xtcp2-nl-tcmon <tc-args> <trigger> [until-ERE...]: the tcmonitor rows'
  # helper, described above; ready is its socket on RTNLGRP_TC's bit 0x8.
  tcmon = mkMonHelper {
    name = "xtcp2-nl-tcmon";
    tool = "tc";
    toolEnv = "NLCAP_TC";
    argsName = "<tc-args>";
    sockMatch = ''$2 == 0 && and(strtonum("0x" $4), 8)'';
  };

  # xtcp2-nl-brmon-ws <bridge-args> <trigger> [until-ERE...]
  #
  # `bridge <bridge-args>` (a `monitor`, with any global options ahead of
  # it) in the background while <trigger> runs, for the brmonitor workbench
  # rows (docs/netlink/gobridge-status.md, 25C), the same helper as
  # xtcp2-nl-tcmon with another readiness test. It is not xtcp2-nl-brmon,
  # whose VLAN canary the BIRD captures keep.
  #
  # bridge_monitor's socket is not found by a group bit: a bare monitor and
  # `all` bind ~RTMGRP_TC, which clears 0x8, and a `vlan` or `vni` monitor
  # binds no group at all and joins RTNLGRP_BRVLAN (33) or RTNLGRP_TUNNEL
  # (35) with a setsockopt, past the 32 bits /proc/net/netlink shows. So the
  # monitor's socket is the NETLINK_ROUTE row whose Inode is one of the
  # monitor's own descriptors (/proc/<pid>/fd/* reading socket:[N]); bridge
  # closes its startup socket in do_monitor and opens the monitor's, so it
  # holds one. Ready is then, as for tc, Dump 0 and Rmem 0 (ll_init_map's
  # link dump over) and a thread blocked in recvmsg(2). NLCAP_BRIDGE names
  # the monitor binary for the hermetic check (nix/checks/nlcap-brmon-ws.nix),
  # whose fake writes the fd links under NLCAP_PROC.
  brmonws = mkMonHelper {
    name = "xtcp2-nl-brmon-ws";
    tool = "bridge";
    toolEnv = "NLCAP_BRIDGE";
    argsName = "<bridge-args>";
    sockPrelude = ''
      # mon_inodes: the inodes of the monitor's sockets, space-separated.
      mon_inodes() {
        local f l
        for f in "$procdir/$mpid"/fd/*; do
          l=$(readlink "$f" 2>/dev/null) || continue
          case $l in
            "socket:["*"]")
              l=''${l#socket:[}
              printf '%s ' "''${l%]}"
              ;;
          esac
        done
      }
    '';
    sockAwkArgs = ''-v inodes="$(mon_inodes)" '';
    sockBegin = ''BEGIN { n = split(inodes, a, " "); for (i = 1; i <= n; i++) mine[a[i]] = 1 } '';
    sockMatch = "$2 == 0 && ($10 in mine)";
  };

  # xtcp2-nl-brmon <canary-dev> <bridge-args> <trigger> <until-ERE>...
  #
  # `bridge <bridge-args>` (a `monitor fdb vlan` or `monitor vlan`) in the
  # background while <trigger> runs, for the bridge VLAN event rows
  # (scripts/brmpls-write-corpus.exp; the BIRD captures in
  # docs/netlink/coverage-status.md). `ip monitor` never joins
  # RTNLGRP_BRVLAN, so an RTM_NEWVLAN or RTM_DELVLAN notification has no
  # subscriber, and no packet, without this.
  #
  # Ready means subscribed. RTNLGRP_BRVLAN is group 33, past the 32 bits
  # /proc/net/netlink shows, and `bridge monitor` joins it with a
  # setsockopt after the bind that joins the rest (bridge/monitor.c), so a
  # canary VLAN, vid 4000 on <canary-dev>, is added until the monitor prints
  # it and deleted and added again if it does not within a second. Seeing
  # it proves both joins. <bridge-args> must therefore name vlan (or all).
  #
  # Then <trigger> runs with `sh -c`, and the monitor is stopped with
  # SIGTERM once its output matches every <until-ERE>, each within 10 s.
  # stdout is the monitor's output; a monitor that never prints the canary,
  # a failed trigger or a timeout is reported on stderr and exits 1; a usage
  # error exits 2. NLCAP_BRIDGE names the bridge binary, for the hermetic
  # check's stand-in.
  brmon = pkgs.writeShellApplication {
    name = "xtcp2-nl-brmon";
    runtimeInputs = with pkgs; [
      coreutils
      gnugrep
      iproute2
    ];
    text = ''
      usage="usage: xtcp2-nl-brmon <canary-dev> <bridge-args> <trigger> <until-ERE>..."
      [ $# -ge 4 ] || {
        echo "$usage" >&2
        exit 2
      }
      canary_dev=$1
      case "$canary_dev" in
        "" | *[!a-zA-Z0-9_.-]*)
          echo "$usage" >&2
          exit 2
          ;;
      esac
      # NLCAP_IP_BIN: as xtcp2-nl-ipmon's (EC0-T01,
      # docs/netlink/goip-parity-events.md). The monitor is `bridge`, so
      # the directory must hold one when NLCAP_BRIDGE names no stand-in;
      # an iproute2 bin always does. NLCAP_BRIDGE still wins for the
      # monitor itself, as it did.
      if [ -n "''${NLCAP_IP_BIN:-}" ]; then
        [ -x "$NLCAP_IP_BIN/ip" ] || {
          echo "xtcp2-nl-brmon: NLCAP_IP_BIN: no ip in $NLCAP_IP_BIN" >&2
          exit 2
        }
        if [ -z "''${NLCAP_BRIDGE:-}" ] && [ ! -x "$NLCAP_IP_BIN/bridge" ]; then
          echo "xtcp2-nl-brmon: NLCAP_IP_BIN: no bridge in $NLCAP_IP_BIN" >&2
          exit 2
        fi
        PATH="$NLCAP_IP_BIN:$PATH"
      fi
      read -ra br_args <<<"$2"
      trigger=$3
      shift 3
      bridge=''${NLCAP_BRIDGE:-bridge}

      out=$(mktemp)
      trap 'rm -f "$out"' EXIT
      "$bridge" "''${br_args[@]}" >"$out" 2>/dev/null &
      mpid=$!

      # wait_match <ERE> <tenths>: poll the monitor's output.
      wait_match() {
        local i
        for ((i = 0; i < $2 * 2; i++)); do
          grep -Eq -- "$1" "$out" && return 0
          sleep 0.05
        done
        return 1
      }

      ready=0
      for _ in 1 2 3 4 5 6 7 8 9 10; do
        "$bridge" vlan add vid 4000 dev "$canary_dev" >/dev/null 2>&1 || true
        if wait_match "^$canary_dev +4000( |$)" 10; then
          ready=1
          break
        fi
        "$bridge" vlan del vid 4000 dev "$canary_dev" >/dev/null 2>&1 || true
      done

      rc=0
      if [ "$ready" -ne 1 ]; then
        echo "xtcp2-nl-brmon: the monitor never printed the canary" >&2
        rc=1
      else
        sh -c "$trigger" || rc=1
        for re in "$@"; do
          if ! wait_match "$re" 100; then
            echo "xtcp2-nl-brmon: no match for $re" >&2
            rc=1
          fi
        done
      fi

      kill -TERM "$mpid" 2>/dev/null || true
      wait "$mpid" 2>/dev/null || true
      cat "$out"
      exit "$rc"
    '';
  };

  # xtcp2-nl-espinudp <src|-> <sport> <dst> <dport> <spi>
  #
  # One ESP-in-UDP datagram from <src>:<sport> to <dst>:<dport>, for the
  # XFRM MAPPING row (C3-T02; docs/netlink/goip-parity-gaps.md). The kernel
  # sends XFRM_MSG_MAPPING when an inbound ESP-in-UDP packet for an SA with
  # a UDP encap decrypts and its outer source address or port is not the
  # SA's (esp_input_done2, net/ipv4/esp4.c). <dport> is opened first as an
  # ESPINUDP socket (UDP_ENCAP), without which the datagram is only a UDP
  # port unreachable, then the ESP is sent from a socket bound to <sport>.
  #
  # The SA uses ecb(cipher_null) with no auth, so the packet needs no keys:
  # the SPI, sequence 1, ten bytes of payload, no padding, pad length 0 and
  # next header 59 (none). Its twelve bytes after the header are a whole
  # number of ESP's 4-byte blocks, and longer than the 2-byte trailer, which
  # esp_remove_trailer requires. The ten bytes make the ESP 20, an IPv4
  # header's length: __xfrm4_udp_encap_rcv (net/ipv4/xfrm4_input.c) tests
  # `skb->len < iphlen + len` while skb->data is still the UDP header, so it
  # drops ESP shorter than that before any lookup. A 12-byte ESP was measured
  # dropped there (a kfree_skb trace in the guest) and never reached the SA.
  #
  # Prints the ESP in hex; with <src> `-`, sends nothing. A bad argument
  # exits 2; a refused socket call, 1.
  espinudp = pkgs.writers.writePython3Bin "xtcp2-nl-espinudp" { } ''
    import ipaddress
    import socket
    import struct
    import sys
    import time

    UDP_ENCAP = 100
    UDP_ENCAP_ESPINUDP = 2
    NEXTHDR_NONE = 59


    def esp(spi):
        return (struct.pack("!II", spi, 1) + bytes(10)
                + struct.pack("!BB", 0, NEXTHDR_NONE))


    def fail(rc, msg):
        print("xtcp2-nl-espinudp: " + msg, file=sys.stderr)
        sys.exit(rc)


    def main():
        if len(sys.argv) != 6:
            fail(2, "usage: xtcp2-nl-espinudp <src|-> <sport> <dst> "
                 "<dport> <spi>")
        try:
            src = None
            if sys.argv[1] != "-":
                src = ipaddress.IPv4Address(sys.argv[1])
            sport = int(sys.argv[2])
            dst = ipaddress.IPv4Address(sys.argv[3])
            dport = int(sys.argv[4])
            spi = int(sys.argv[5], 0)
        except ValueError as e:
            fail(2, str(e))
        for name, port in (("sport", sport), ("dport", dport)):
            if not 0 < port < 65536:
                fail(2, "%s out of range: %d" % (name, port))
        # 0 is the non-ESP marker and 1-255 are reserved (RFC 4303).
        if not 256 <= spi < 1 << 32:
            fail(2, "spi out of range: %d" % spi)
        pkt = esp(spi)
        print(pkt.hex())
        if src is None:
            return
        try:
            r = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            r.setsockopt(socket.IPPROTO_UDP, UDP_ENCAP, UDP_ENCAP_ESPINUDP)
            r.bind((str(dst), dport))
            s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            s.bind((str(src), sport))
            s.sendto(pkt, (str(dst), dport))
            # The encap socket stays open while the kernel takes the
            # datagram in.
            time.sleep(0.5)
        except OSError as e:
            fail(1, str(e))


    main()
  '';

  # xtcp2-nl-ra <dev|-> <src-link-local> <prefix/len> [router-lifetime
  #   [preferred-lifetime]]
  #
  # One router advertisement, for the prefix event rows (C1-T04;
  # docs/netlink/goip-parity-gaps.md). The kernel sends RTM_NEWPREFIX only
  # when it takes a prefix information option from a received RA
  # (addrconf_prefix_rcv, net/ipv6/addrconf.c), and nothing in iproute2
  # sends one. The RA goes to ff02::1 out of <dev> from <src>, with hop
  # limit 255 as ndisc requires, a router lifetime of 0 so the receiver
  # adds no default route, and one option: <prefix>, on-link, not
  # autonomous, so no address with a random interface id is made from it.
  # The optional lifetimes widen that (EC2's prefix corners):
  # <router-lifetime> nonzero lets the receiver add the default route the
  # RA's source is the gateway of, and <preferred-lifetime> 0 is the
  # deprecated prefix. The kernel fills in the ICMPv6 checksum. Multicast
  # loop is off: <dev> would otherwise take its own RA, and send a second
  # RTM_NEWPREFIX.
  #
  # The receiver is the other end of a veth in the same namespace, so it
  # needs accept_ra_from_local: the kernel drops an RA whose source is one
  # of its own addresses otherwise. A <dev> of `-` prints the message in hex
  # and sends nothing. A bad argument exits 2; a send the kernel refuses, 1.
  ra = pkgs.writers.writePython3Bin "xtcp2-nl-ra" { } ''
    import ipaddress
    import socket
    import struct
    import sys

    ND_ROUTER_ADVERT = 134
    ND_OPT_PREFIX_INFORMATION = 3
    PIO_ONLINK = 0x80
    CUR_HOP_LIMIT = 64
    VALID = 600
    PREFERRED = 300
    ALL_NODES = "ff02::1"


    def advert(prefix, router_lifetime, preferred):
        head = struct.pack("!BBHBBHII", ND_ROUTER_ADVERT, 0, 0,
                           CUR_HOP_LIMIT, 0, router_lifetime, 0, 0)
        pio = struct.pack("!BBBBIII", ND_OPT_PREFIX_INFORMATION, 4,
                          prefix.prefixlen, PIO_ONLINK, VALID, preferred, 0)
        return head + pio + prefix.network_address.packed


    def fail(rc, msg):
        print("xtcp2-nl-ra: " + msg, file=sys.stderr)
        sys.exit(rc)


    def num(arg, what):
        try:
            return int(arg)
        except ValueError:
            fail(2, "bad " + what + ": " + arg)


    def main():
        if len(sys.argv) not in (4, 5, 6):
            fail(2, "usage: xtcp2-nl-ra <dev|-> <src-link-local> <prefix/len>"
                    " [router-lifetime [preferred-lifetime]]")
        dev, src, arg = sys.argv[1:4]
        router_lifetime = (num(sys.argv[4], "router-lifetime")
                           if len(sys.argv) > 4 else 0)
        preferred = (num(sys.argv[5], "preferred-lifetime")
                     if len(sys.argv) > 5 else PREFERRED)
        try:
            prefix = ipaddress.IPv6Network(arg)
            source = ipaddress.IPv6Address(src)
        except ValueError as e:
            fail(2, str(e))
        if not source.is_link_local:
            fail(2, "not a link-local source: " + src)
        if preferred > VALID:
            fail(2, "preferred beyond the valid lifetime: " + str(preferred))
        msg = advert(prefix, router_lifetime, preferred)
        if dev == "-":
            print(msg.hex())
            return
        try:
            ifindex = socket.if_nametoindex(dev)
        except OSError:
            fail(2, "no such device: " + dev)
        try:
            s = socket.socket(socket.AF_INET6, socket.SOCK_RAW,
                              socket.IPPROTO_ICMPV6)
            s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_MULTICAST_HOPS, 255)
            s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_MULTICAST_IF, ifindex)
            s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_MULTICAST_LOOP, 0)
            s.bind((src, 0, 0, ifindex))
            s.sendto(msg, (ALL_NODES, 0, 0, ifindex))
        except OSError as e:
            fail(1, "send: " + str(e))


    main()
  '';

  # xtcp2-nl-tcp <server-addr> <client-addr> [port]
  #
  # One TCP connection from <client-addr> to <server-addr>, both local, for
  # the tcp_metrics rows (C2-T01; docs/netlink/goip-parity-gaps.md). The
  # kernel saves a metrics entry when a connection with an RTT sample
  # closes (tcp_update_metrics, net/ipv4/tcp_metrics.c): the client's when
  # it enters TIME_WAIT, the server's when its LAST_ACK is answered. One
  # byte goes each way, the client shuts down first, and the helper then
  # waits, reading /proc/net/tcp*, until no socket on the port is left in
  # LAST_ACK, so both entries exist when it returns. It makes no netlink
  # call, so a row may run it inside its capture window.
  #
  # Prints `tcp <client> -> <server>:<port> closed`, an IPv6 server in
  # brackets. A bad argument exits
  # 2; a socket error, or a LAST_ACK that does not clear in 2 s, 1.
  tcp = pkgs.writers.writePython3Bin "xtcp2-nl-tcp" { } ''
    import ipaddress
    import socket
    import sys
    import time

    LAST_ACK = "09"


    def fail(rc, msg):
        print("xtcp2-nl-tcp: " + msg, file=sys.stderr)
        sys.exit(rc)


    def last_ack(port):
        want = ":%04X" % port
        for name in ("/proc/net/tcp", "/proc/net/tcp6"):
            try:
                with open(name) as f:
                    lines = f.readlines()[1:]
            except OSError:
                continue
            for line in lines:
                cols = line.split()
                if cols[1].endswith(want) and cols[3] == LAST_ACK:
                    return True
        return False


    def main():
        if len(sys.argv) not in (3, 4):
            fail(2, "usage: xtcp2-nl-tcp <server-addr> <client-addr> [port]")
        try:
            server = ipaddress.ip_address(sys.argv[1])
            client = ipaddress.ip_address(sys.argv[2])
            port = int(sys.argv[3]) if len(sys.argv) == 4 else 7171
        except ValueError as e:
            fail(2, str(e))
        if server.version != client.version:
            fail(2, "the two addresses are of different families")
        if not 0 < port < 65536:
            fail(2, "port out of range: %d" % port)
        fam = socket.AF_INET if server.version == 4 else socket.AF_INET6
        try:
            lsn = socket.socket(fam, socket.SOCK_STREAM)
            lsn.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            lsn.bind((str(server), port))
            lsn.listen(1)
            cli = socket.socket(fam, socket.SOCK_STREAM)
            cli.bind((str(client), 0))
            cli.connect((str(server), port))
            srv, _ = lsn.accept()
            cli.sendall(b"x")
            srv.recv(1)
            srv.sendall(b"y")
            cli.recv(1)
            cli.shutdown(socket.SHUT_WR)
            srv.recv(1)
            srv.close()
            cli.recv(1)
            cli.close()
            lsn.close()
        except OSError as e:
            fail(1, str(e))
        deadline = time.monotonic() + 2
        while last_ack(port):
            if time.monotonic() > deadline:
                fail(1, "LAST_ACK on port %d did not clear" % port)
            time.sleep(0.01)
        dst = ("[%s]" if server.version == 6 else "%s") % server
        print("tcp %s -> %s:%d closed" % (client, dst, port))


    main()
  '';

  # xtcp2-nl-mrt <4|6> <table> <devs> [mfc...] <ready-file>
  #
  # A multicast routing table held open, for the mroute rows (W10). The
  # kernel keeps one only while a socket holds MRT_INIT (MRT6_INIT), and
  # adds a VIF or an MFC entry only through that socket's setsockopt, so
  # this takes MRT_TABLE (when <table> is not 0) and MRT_INIT, adds a VIF
  # per device in <devs> (comma separated, VIF i is the i-th) and each MFC
  # entry, source/group/parent/oif+oif..., touches <ready-file>, and holds
  # the socket until it is killed. The calls, their order and their
  # structs are the workbench's holder's (mrtScript in
  # tools/nlcapgen/matrix_mroute.go), so a goip-parity row sees the table
  # the corpus row captured. The MFC entries are static, so nothing ages.
  #
  # A bad argument exits 2, before any socket is opened; a failed socket
  # call, 1.
  mrt = pkgs.writers.writePython3Bin "xtcp2-nl-mrt" { } ''
    import ipaddress
    import signal
    import socket
    import struct
    import sys

    MRT_INIT, MRT_ADD_VIF, MRT_ADD_MFC, MRT_TABLE = 200, 202, 204, 209
    VIFF_USE_IFINDEX = 8
    MAXVIFS = 32


    def fail(rc, msg):
        print("xtcp2-nl-mrt: " + msg, file=sys.stderr)
        sys.exit(rc)


    def parse_mfc(v6, m, nvifs):
        parts = m.split("/")
        if len(parts) != 4:
            fail(2, "an MFC entry is source/group/parent/oif+oif: " + m)
        try:
            src = ipaddress.ip_address(parts[0])
            grp = ipaddress.ip_address(parts[1])
            parent = int(parts[2])
            oifs = [int(n) for n in parts[3].split("+") if n]
        except ValueError as e:
            fail(2, str(e))
        if src.version != (6 if v6 else 4) or grp.version != src.version:
            fail(2, "an MFC entry of the other family: " + m)
        for k in [parent] + oifs:
            if not 0 <= k < nvifs:
                fail(2, "VIF %d out of range in %s" % (k, m))
        return src, grp, parent, oifs


    def sa6(a):
        return struct.pack("HHI16sI", socket.AF_INET6, 0, 0, a.packed, 0)


    def main():
        if len(sys.argv) < 5:
            fail(2, "usage: xtcp2-nl-mrt <4|6> <table> <devs> [mfc...]"
                    " <ready-file>")
        if sys.argv[1] not in ("4", "6"):
            fail(2, "family is 4 or 6, not " + sys.argv[1])
        v6 = sys.argv[1] == "6"
        try:
            table = int(sys.argv[2])
        except ValueError as e:
            fail(2, str(e))
        if not 0 <= table < 1 << 32:
            fail(2, "table out of range: %d" % table)
        devs = [d for d in sys.argv[3].split(",") if d]
        if not devs or len(devs) > MAXVIFS:
            fail(2, "1 to %d devices, not %d" % (MAXVIFS, len(devs)))
        mfcs = [parse_mfc(v6, m, len(devs)) for m in sys.argv[4:-1]]
        ready = sys.argv[-1]
        try:
            idx = [socket.if_nametoindex(d) for d in devs]
            if v6:
                s = socket.socket(socket.AF_INET6, socket.SOCK_RAW,
                                  socket.IPPROTO_ICMPV6)
                lvl = socket.IPPROTO_IPV6
            else:
                s = socket.socket(socket.AF_INET, socket.SOCK_RAW,
                                  socket.IPPROTO_IGMP)
                lvl = socket.IPPROTO_IP
            if table:
                s.setsockopt(lvl, MRT_TABLE, struct.pack("I", table))
            s.setsockopt(lvl, MRT_INIT, struct.pack("i", 1))
            for i, x in enumerate(idx):
                if v6:
                    vif = struct.pack("HBBH2xI", i, 0, 1, x, 0)
                else:
                    vif = struct.pack("HBBIiI", i, VIFF_USE_IFINDEX, 1, 0,
                                      x, 0)
                s.setsockopt(lvl, MRT_ADD_VIF, vif)
            for src, grp, parent, oifs in mfcs:
                bits = bytearray(32)
                for k in oifs:
                    if v6:
                        bits[k // 8] |= 1 << (k % 8)
                    else:
                        bits[k] = 1
                if v6:
                    mfc = struct.pack("28s28sH2x32s", sa6(src), sa6(grp),
                                      parent, bytes(bits))
                else:
                    mfc = struct.pack("4s4sH32s2xIIIi", src.packed,
                                      grp.packed, parent, bytes(bits),
                                      0, 0, 0, 0)
                s.setsockopt(lvl, MRT_ADD_MFC, mfc)
            open(ready, "w").close()
        except OSError as e:
            fail(1, str(e))
        signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
        while True:
            signal.pause()


    main()
  '';

  # xtcp2-nl-ioam <dst|-> <ioam-namespace> [tries]
  #
  # `ip ioam monitor` while a traced packet arrives, for the IOAM6 event row
  # (C2-T03; docs/netlink/goip-parity-gaps.md). The kernel sends
  # IOAM6_EVENT_TRACE when it takes an IPv6 packet whose hop-by-hop header
  # holds an IOAM pre-allocated trace option for a namespace it knows, on a
  # device with ioam6_enabled (ipv6_hop_ioam, net/ipv6/exthdrs.c), and only
  # while something is subscribed. The header is two bytes of PadN, so the
  # option starts 4n-aligned as the kernel requires, then the option: trace
  # type bit 0 (hop limit and node id, one 4-byte word a node), room for
  # two nodes. It goes on a UDP datagram to <dst> port 9, set with
  # IPV6_HOPOPTS, which needs CAP_NET_RAW.
  #
  # The monitor runs line-buffered; a datagram is sent every 0.2 s until it
  # prints a line, or <tries> (25) have gone. Prints the monitor's lines. A
  # <dst> of `-` prints the header in hex and sends nothing. A bad argument
  # exits 2; a refused socket option or send, or no event, 1.
  ioam = pkgs.writers.writePython3Bin "xtcp2-nl-ioam" { } ''
    import ipaddress
    import os
    import select
    import socket
    import struct
    import subprocess
    import sys

    IPV6_HOPOPTS = 54
    IPV6_TLV_PADN = 1
    IPV6_TLV_IOAM = 49
    IOAM6_TYPE_PREALLOC = 0
    TRACE_TYPE = 0x80000000
    NODELEN = 1
    REMLEN = 2


    def hopopts(ns):
        trace = struct.pack("!HBBI", ns, NODELEN << 3, REMLEN, TRACE_TYPE)
        trace += bytes(REMLEN * 4)
        opt = struct.pack("!BBBB", IPV6_TLV_IOAM, 2 + len(trace), 0,
                          IOAM6_TYPE_PREALLOC) + trace
        body = struct.pack("!BB", IPV6_TLV_PADN, 0) + opt
        return struct.pack("!BB", 0, (2 + len(body)) // 8 - 1) + body


    def fail(rc, msg):
        print("xtcp2-nl-ioam: " + msg, file=sys.stderr)
        sys.exit(rc)


    def main():
        # NLCAP_IP_BIN: a directory whose `ip` runs the monitor instead of
        # the iproute2 on PATH (EC0-T01, docs/netlink/goip-parity-events.md;
        # see xtcp2-nlcap). Checked first, as xtcp2-nlcap does.
        ip_bin = os.environ.get("NLCAP_IP_BIN", "")
        if ip_bin:
            if not os.access(os.path.join(ip_bin, "ip"), os.X_OK):
                fail(2, "NLCAP_IP_BIN: no ip in " + ip_bin)
            os.environ["PATH"] = (ip_bin + os.pathsep
                                  + os.environ.get("PATH", ""))
        if len(sys.argv) not in (3, 4):
            fail(2, "usage: xtcp2-nl-ioam <dst|-> <ioam-namespace> [tries]")
        try:
            ns = int(sys.argv[2], 0)
            tries = int(sys.argv[3]) if len(sys.argv) == 4 else 25
            dst = None
            if sys.argv[1] != "-":
                dst = ipaddress.IPv6Address(sys.argv[1])
        except ValueError as e:
            fail(2, str(e))
        if not 0 <= ns < 65536:
            fail(2, "namespace out of range: %d" % ns)
        if tries < 1:
            fail(2, "tries must be at least 1: %d" % tries)
        hdr = hopopts(ns)
        if dst is None:
            print(hdr.hex())
            return
        try:
            s = socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
            s.setsockopt(socket.IPPROTO_IPV6, IPV6_HOPOPTS, hdr)
        except OSError as e:
            fail(1, "send: " + str(e))
        mon = subprocess.Popen(["stdbuf", "-oL", "ip", "ioam", "monitor"],
                               stdout=subprocess.PIPE, text=True)
        lines = []
        try:
            for _ in range(tries):
                s.sendto(b"x", (str(dst), 9))
                ready, _, _ = select.select([mon.stdout], [], [], 0.2)
                if ready:
                    lines.append(mon.stdout.readline())
                    break
        except OSError as e:
            fail(1, "send: " + str(e))
        finally:
            mon.terminate()
            mon.wait()
        if not lines or not lines[0]:
            fail(1, "no trace event after %d datagrams" % tries)
        sys.stdout.write("".join(lines))


    main()
  '';

  # xtcp2-nl-mptcp conn <server> [extra-subflows]
  # xtcp2-nl-mptcp monitor <trigger> <until-RE>...
  #
  # MPTCP connections and `ip mptcp monitor`, for the mptcp_pm event rows
  # (C2-T04; docs/netlink/goip-parity-gaps.md).
  #
  # conn: one MPTCP connection inside the namespace, from the kernel's
  # choice of source to <server> on an ephemeral port, a byte each way so
  # the connection is fully established, then held until the client has
  # <extra-subflows> (0) subflows beyond the first (MPTCP_INFO's
  # mptcpi_subflows), which the in-kernel path manager opens from the
  # namespace's subflow endpoints, then closed. Prints what it made.
  #
  # monitor: `ip mptcp monitor` while <trigger> runs with `sh -c`, as
  # xtcp2-nl-ipmon is for `ip monitor`. Subscribed can't be read from
  # outside, so a canary MPTCP listener on 127.0.0.1 is opened and closed
  # until the monitor prints its LISTENER_CREATED (the kernel builds an
  # event only while something listens), then its LISTENER_CLOSED is
  # awaited, so the output starts with exactly that pair. Then the trigger
  # runs, and the monitor is stopped once its output matches every
  # <until-RE> (Python syntax, searched across the whole output so far, so
  # `(?s)A.*A` waits for two), each within 10 s. Prints the monitor's
  # lines.
  #
  # A bad argument exits 2; a failed socket call, trigger or wait, 1.
  mptcp = pkgs.writers.writePython3Bin "xtcp2-nl-mptcp" { } ''
    import ipaddress
    import os
    import re
    import select
    import socket
    import subprocess
    import sys
    import time

    IPPROTO_MPTCP = 262
    SOL_MPTCP = 284
    MPTCP_INFO = 1
    CANARY = "127.0.0.1"


    def fail(rc, msg):
        print("xtcp2-nl-mptcp: " + msg, file=sys.stderr)
        sys.exit(rc)


    def usage():
        fail(2, "usage: xtcp2-nl-mptcp conn <server> [extra-subflows]"
             " | monitor <trigger> <until-RE>...")


    def mptcp_socket(addr):
        fam = socket.AF_INET6 if addr.version == 6 else socket.AF_INET
        return socket.socket(fam, socket.SOCK_STREAM, IPPROTO_MPTCP)


    def extra_subflows(s):
        return s.getsockopt(SOL_MPTCP, MPTCP_INFO, 8)[0]


    def conn(server, want):
        try:
            lsn = mptcp_socket(server)
            lsn.bind((str(server), 0))
            lsn.listen(1)
            port = lsn.getsockname()[1]
            cli = mptcp_socket(server)
            cli.connect((str(server), port))
            srv, _ = lsn.accept()
            cli.sendall(b"x")
            srv.recv(1)
            srv.sendall(b"y")
            cli.recv(1)
            deadline = time.monotonic() + 3
            got = extra_subflows(cli)
            while got < want:
                if time.monotonic() > deadline:
                    fail(1, "%d of %d extra subflows after 3 s" % (got, want))
                time.sleep(0.01)
                got = extra_subflows(cli)
            cli.close()
            srv.close()
            lsn.close()
        except OSError as e:
            fail(1, str(e))
        dst = ("[%s]" if server.version == 6 else "%s") % server
        print("mptcp -> %s:%d closed, %d extra subflows" % (dst, port, got))


    class Monitor:
        def __init__(self):
            self.proc = subprocess.Popen(["ip", "mptcp", "monitor"],
                                         stdout=subprocess.PIPE)
            self.lines = []
            self.part = b""

        def wait(self, rx, secs):
            deadline = time.monotonic() + secs
            while True:
                if rx.search("".join(self.lines)):
                    return True
                left = deadline - time.monotonic()
                if left <= 0:
                    return False
                fd = self.proc.stdout.fileno()
                ready, _, _ = select.select([fd], [], [], left)
                if not ready:
                    return False
                data = os.read(fd, 4096)
                if not data:
                    return False
                *done, self.part = (self.part + data).split(b"\n")
                self.lines += [d.decode() + "\n" for d in done]

        def stop(self):
            self.proc.terminate()
            self.proc.wait()
            return "".join(self.lines)


    def canary(mon):
        addr = ipaddress.ip_address(CANARY)
        for _ in range(10):
            lsn = mptcp_socket(addr)
            lsn.bind((CANARY, 0))
            lsn.listen(1)
            port = lsn.getsockname()[1]
            lsn.close()
            ev = r"\[ *%%s\] saddr4=%s sport=%d$" % (re.escape(CANARY), port)
            if mon.wait(re.compile(ev % "LISTENER_CREATED", re.M), 1):
                return mon.wait(re.compile(ev % "LISTENER_CLOSED", re.M), 10)
        return False


    def monitor(trigger, until):
        try:
            res = [re.compile(r) for r in until]
        except re.error as e:
            fail(2, "bad RE: " + str(e))
        mon = Monitor()
        rc = 0
        try:
            if not canary(mon):
                print("xtcp2-nl-mptcp: the monitor never printed the canary",
                      file=sys.stderr)
                rc = 1
            else:
                if subprocess.run(["sh", "-c", trigger]).returncode != 0:
                    rc = 1
                for rx in res:
                    if not mon.wait(rx, 10):
                        print("xtcp2-nl-mptcp: no match for " + rx.pattern,
                              file=sys.stderr)
                        rc = 1
        except OSError as e:
            print("xtcp2-nl-mptcp: " + str(e), file=sys.stderr)
            rc = 1
        sys.stdout.write(mon.stop())
        sys.exit(rc)


    def main():
        # NLCAP_IP_BIN: a directory whose `ip` runs the monitor instead of
        # the iproute2 on PATH (EC0-T01, docs/netlink/goip-parity-events.md;
        # see xtcp2-nlcap). Checked first, for every mode, as xtcp2-nlcap
        # does.
        ip_bin = os.environ.get("NLCAP_IP_BIN", "")
        if ip_bin:
            if not os.access(os.path.join(ip_bin, "ip"), os.X_OK):
                fail(2, "NLCAP_IP_BIN: no ip in " + ip_bin)
            os.environ["PATH"] = (ip_bin + os.pathsep
                                  + os.environ.get("PATH", ""))
        if len(sys.argv) < 3:
            usage()
        if sys.argv[1] == "conn" and len(sys.argv) in (3, 4):
            try:
                server = ipaddress.ip_address(sys.argv[2])
                want = int(sys.argv[3]) if len(sys.argv) == 4 else 0
            except ValueError as e:
                fail(2, str(e))
            if want < 0:
                fail(2, "extra subflows must be at least 0: %d" % want)
            conn(server, want)
        elif sys.argv[1] == "monitor" and len(sys.argv) >= 4:
            monitor(sys.argv[2], sys.argv[3:])
        else:
            usage()


    main()
  '';

  # xtcp2-nl-frames DEV COUNT BYTES - send COUNT frames of BYTES zero bytes
  # out of DEV from a packet socket, so a dummy's counters are exact. The
  # numx rows' traffic (tools/nlcapgen/matrix_numx.go) as a program.
  frames = pkgs.writers.writePython3Bin "xtcp2-nl-frames" { } ''
    import socket
    import sys

    if len(sys.argv) != 4:
        print("usage: xtcp2-nl-frames DEV COUNT BYTES", file=sys.stderr)
        sys.exit(2)
    dev, count, size = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
    with socket.socket(socket.AF_PACKET, socket.SOCK_RAW) as s:
        s.bind((dev, 0x0800))
        for _ in range(count):
            s.send(bytes(size))
    print("frames %s %d x %d" % (dev, count, size))
  '';

  # xtcp2-nl-tunhold [--add] DEV FLAGS READY - attach to the tun/tap device
  # DEV with TUNSETIFF and the flags FLAGS (the device's own, so the attach
  # changes none of them), write its pid to READY, and hold the fd until
  # killed. --add first makes DEV (`ip tuntap add DEV mode tap`), for a
  # holder in a namespace of its own. It is the
  # workbench corpus's tunHolderScript (tools/nlcapgen/matrix_tuntap.go) as
  # a program: `ip tuntap show` walks /proc for the fds a tun device has
  # open and prints their owners (`Attached to processes:`), so a row about
  # that walk needs a process that holds one. W8 (ws-breadth-status.md).
  tunhold = pkgs.writers.writePython3Bin "xtcp2-nl-tunhold" { } ''
    import fcntl
    import os
    import struct
    import subprocess
    import sys
    import time

    TUNSETIFF = 0x400454CA

    args = sys.argv[1:]
    add = args[:1] == ["--add"]
    if add:
        args = args[1:]
    if len(args) != 3:
        print("usage: xtcp2-nl-tunhold [--add] DEV FLAGS READY",
              file=sys.stderr)
        sys.exit(2)
    if add:
        subprocess.run(["ip", "tuntap", "add", args[0], "mode", "tap"],
                       check=True)
    fd = os.open("/dev/net/tun", os.O_RDWR)
    ifr = struct.pack("16sH", args[0].encode(), int(args[1], 0))
    fcntl.ioctl(fd, TUNSETIFF, ifr)
    with open(args[2], "w") as f:
        f.write("%d\n" % os.getpid())
    while True:
        time.sleep(3600)
  '';
in
pkgs.writeShellApplication {
  name = "xtcp2-nlcap";
  # For nix/checks/vm-lib-exp.nix, which runs xtcp2-nl-ipmon's,
  # xtcp2-nl-brmon's, xtcp2-nl-xfrmmon's, xtcp2-nl-espinudp's,
  # xtcp2-nl-ra's, xtcp2-nl-tcp's, xtcp2-nl-mrt's, xtcp2-nl-ioam's and xtcp2-nl-mptcp's
  # hermetic rows.
  passthru = {
    inherit
      ipmon
      brmon
      brmonws
      tcmon
      xfrmmon
      espinudp
      ra
      tcp
      mrt
      ioam
      mptcp
      tunhold
      frames
      ;
  };
  runtimeInputs = with pkgs; [
    mcdump
    ipmon
    brmon
    brmonws
    tcmon
    xfrmmon
    espinudp
    ra
    tcp
    mrt
    ioam
    mptcp
    tunhold
    frames
    coreutils
    gawk
    gnugrep
    gnutar
    gzip
    iproute2
    kmod
    rdma-core
    smcroute
    strace
    tcpdump
    util-linux
  ];
  text = ''
    set -euo pipefail

    # NLCAP_OUT exists for nix/checks/vm-lib-exp.nix, which runs this helper
    # in a build sandbox where /tmp is not the place to write. No guest sets it.
    OUT=''${NLCAP_OUT:-/tmp/nlcap}
    IFACE=nlmon0

    # Seconds to wait for tcpdump's socket to come up before giving up on a
    # capture attempt. Generous: this is a bound on a pathology, not a tuning
    # knob, and nothing waits the full time in the normal case.
    BIND_TIMEOUT=10

    # Seconds to wait for the stop sentinel to appear in the capture file.
    # Also a bound on a pathology rather than a tuning knob: measured in the
    # guest the sentinel is readable on the first poll.
    SENTINEL_TIMEOUT=10

    # The sentinel command, and the pcap filter that finds what it emitted.
    # Kept next to each other because they are one decision: change the
    # command and the protocol number changes with it. See the header for why
    # this particular command.
    SENTINEL_CMD='ss -x'
    SENTINEL_FILTER='ether[14:2]==4'

    # PROTOCOLS
    #
    # The netlink protocol a fixture keeps, as sll_protocol at offset 14 (see
    # capture() for how that offset was measured). `cap`, `capio`, `write` and
    # `filter` take `--proto <name>` ahead of their arguments; without it a
    # row is NETLINK_ROUTE, which is what every row before generic netlink and
    # XFRM was. The names are the ones a fixture's file name carries,
    # netlink_<name>_<what>.pcap, and capture() holds a row to that.
    #
    # The numbers are include/uapi/linux/netlink.h's: NETLINK_ROUTE 0,
    # NETLINK_XFRM 6, NETLINK_GENERIC 16, and NETLINK_SOCK_DIAG 4 for the ss
    # rows. All four pass netlink_filter_tap() (net/netlink/af_netlink.c), so
    # nlmon sees them. The `ss -x` sentinel is itself NETLINK_SOCK_DIAG, so a
    # sock_diag row closes its window on `ip link show dev lo` instead: one
    # NETLINK_ROUTE dump, tapped and countable alike, which the row's filter
    # drops. Either way the sentinel never shares the row's protocol.
    #
    # generic+route keeps NETLINK_GENERIC and NETLINK_ROUTE together, for a
    # genl command that also talks rtnetlink: `ip mptcp endpoint show` names
    # an endpoint's dev through ll_init_map's RTM_GETLINK dump, on ip's
    # rtnetlink socket, and a replay of its output needs that dump too. The
    # row's namespace is quiet, so the route records kept are the command's
    # own; the ss -x sentinel is still dropped.
    PROTO_FILTER='ether[14:2]==0'
    PROTO_NAME=route

    # stamp <phase> - log the time at which <phase> ended, for the parity
    # runner's --timing (tools/paritytiming). Without NLCAP_TIMING, nothing.
    stamp() {
      if [ -n "''${NLCAP_TIMING:-}" ]; then
        printf 's\t%s\t%s\n' "''${EPOCHREALTIME/[.,]/}" "$1" >>"$NLCAP_TIMING"
      fi
    }
    stamp start

    mkdir -p "$OUT"

    die() {
      echo "NLCAP_ERR $*" >&2
      exit 2
    }

    # NLCAP_IP_BIN: a directory whose `ip` the commands run instead of the
    # iproute2 in runtimeInputs, which writeShellApplication put first on
    # PATH. The workbench's `batch --ip` sets it to a store path's bin, so
    # one guest captures the same rows at two iproute2 versions
    # (docs/netlink/goip-parity-next.md, NC0-T01). The monitor helpers put
    # it first on their own PATH the same way (EC0-T01,
    # docs/netlink/goip-parity-events.md).
    if [ -n "''${NLCAP_IP_BIN:-}" ]; then
      [ -x "$NLCAP_IP_BIN/ip" ] || die "NLCAP_IP_BIN: no ip in $NLCAP_IP_BIN"
      PATH="$NLCAP_IP_BIN:$PATH"
    fi

    # set_proto <name> - set PROTO_FILTER and PROTO_NAME, or die on a name
    # that is not one of the PROTOCOLS.
    set_proto() {
      case "$1" in
        route) PROTO_FILTER='ether[14:2]==0' ;;
        xfrm) PROTO_FILTER='ether[14:2]==6' ;;
        generic) PROTO_FILTER='ether[14:2]==16' ;;
        generic+route) PROTO_FILTER='ether[14:2]==16 or ether[14:2]==0' ;;
        sock_diag)
          PROTO_FILTER='ether[14:2]==4'
          SENTINEL_CMD='ip link show dev lo'
          SENTINEL_FILTER='ether[14:2]==0'
          ;;
        *) die "unknown netlink protocol '$1'; want route, generic, generic+route, xfrm or sock_diag" ;;
      esac
      PROTO_NAME=$1
    }

    # nl_filter <in> <out> - keep only the records of the row's protocol(s).
    nl_filter() {
      tcpdump -r "$1" -w "$2" "$PROTO_FILTER" >/dev/null 2>&1 || true
    }

    # Poll a file until it contains a pattern, or the holder process dies, or
    # the deadline passes. Returns 0 only on a match.
    wait_for_line() {
      local file=$1 pattern=$2 pid=$3 deadline
      deadline=$(( $(date +%s) + BIND_TIMEOUT ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        if grep -q "$pattern" "$file" 2>/dev/null; then
          return 0
        fi
        if ! kill -0 "$pid" 2>/dev/null; then
          return 1
        fi
        # 50 ms, not a second: this is the inner loop of every capture and the
        # condition usually holds on the first or second pass.
        sleep 0.05
      done
      return 1
    }

    pkt_count() {
      local n
      n="$(tcpdump --count -r "$1" "''${2-}" 2>/dev/null | cut -d' ' -f1)" || n=""
      case "$n" in
        "" | *[!0-9]*) echo 0 ;;
        *) echo "$n" ;;
      esac
    }

    # tcpdump_drops <stderr-file>
    #
    # Print the count from tcpdump's exit line `N packet(s) dropped by
    # kernel`. Returns non-zero unless exactly one such line is there: a
    # tcpdump that died before printing its statistics has no count, and that
    # is not the same as 0. `dropped by interface`, which some builds also
    # print, is the driver's counter and not this one.
    tcpdump_drops() {
      awk 'NF == 5 && $1 ~ /^[0-9]+$/ && $2 ~ /^packets?$/ && $3 == "dropped" &&
        $4 == "by" && $5 == "kernel" { n = $1; c++ }
        END { if (c != 1) exit 1; print n }' "$1"
    }

    # Poll a pcap that tcpdump is still writing until it holds at least one
    # datagram matching <filter>. Returns 0 only on a match.
    #
    # Reading a file under an active writer is safe here because tcpdump is run
    # with -U, which flushes after each packet, so a record is either wholly
    # present or wholly absent. A read that catches the file mid-record makes
    # `tcpdump -r` fail, pkt_count returns 0, and this polls again - so the
    # torn-record case costs one iteration rather than a wrong answer.
    wait_for_pkts() {
      local file=$1 filter=$2 deadline n
      deadline=$(( $(date +%s) + SENTINEL_TIMEOUT ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        n="$(pkt_count "$file" "$filter")"
        if [ "$n" -ge 1 ]; then
          return 0
        fi
        sleep 0.05
      done
      return 1
    }

    # --- subcommands ------------------------------------------------------

    # ns-add <ns>
    #
    # A throwaway namespace with its own nlmon0, and the belt-and-braces half
    # of the design. The guest is already quiet, so isolation is not strictly
    # required - but netlink taps are PER-NETNS (af_netlink.c registers
    # netlink_tap_net_ops as pernet_operations, and netlink_deliver_tap()
    # takes its tap list from net_generic(net, netlink_tap_net_id)), so an
    # nlmon0 created in here cannot see the guest's own systemd/networkd
    # traffic at all. Capture pollution is absent rather than filtered, and it
    # stays absent even if a later flavor change makes the guest chattier.
    cmd_ns_add() {
      local ns=$1
      modprobe nlmon 2>/dev/null || true
      modprobe dummy 2>/dev/null || true
      modprobe veth 2>/dev/null || true
      modprobe bridge 2>/dev/null || true
      stamp modprobe

      stop_held_mroute "$ns"
      stop_held_tun "$ns"
      stamp held
      ip netns del "$ns" 2>/dev/null || true
      stamp ns-del
      ip netns add "$ns" || die "cannot create netns $ns"
      stamp ns-add
      ip -n "$ns" link set lo up || die "cannot bring up lo in $ns"
      ip -n "$ns" link add "$IFACE" type nlmon || die "cannot create $IFACE in $ns"
      ip -n "$ns" link set dev "$IFACE" up || die "cannot bring up $IFACE in $ns"
      stamp ns-links
      echo "NLCAP_NS_OK $ns"
    }

    # stop_held_mroute <ns> - end a daemon mroute-start or a holder mrt left
    # in <ns>, which would otherwise outlive the namespace's name and hold it
    # open: a goip-parity read row's `smcroute` or `mrt` Setup step starts
    # one in the row's namespace, and the next row's ns-add recreates that
    # namespace.
    stop_held_mroute() {
      if [ -e "$MHOLD/$1.hold" ]; then
        cmd_mroute_stop "$1" >/dev/null
      fi
    }

    # stop_held_tun <ns> - end the holders tunhold left for <ns>: a
    # goip-parity read row's `tunhold` Setup steps start them, and
    # `ip tuntap show` walks all of /proc, not the row's namespace (T22), so
    # a holder outliving its row would be listed by the next one.
    stop_held_tun() {
      if [ -e "$THOLD/$1.pids" ]; then
        cmd_tunhold_stop "$1" >/dev/null
      fi
    }

    # ns-init <ns>
    #
    # ns-add's twin for a genl family the kernel registers with netnsok
    # false - vdpa (drivers/vdpa/vdpa.c, vdpa_nl_family) - whose commands
    # answer only in init_net: from any other namespace genl_family_rcv_msg()
    # refuses them and the tool reports it cannot reach the family. <ns> is
    # bound to pid 1's namespace (`ip netns attach`), so every later
    # `ip netns exec <ns>` - the row's pre steps, write and capio - runs in
    # init_net, and nlmon0 is created there.
    #
    # The isolation argument above no longer holds: the guest's own daemons
    # share this tap. What keeps the capture clean is the protocol filter
    # (nl_filter), which drops every family but the row's, and a quiet
    # guest's generic-netlink traffic being nil. Two fresh-boot batches
    # agreeing is the check. A row that uses this must run serial: init_net
    # is one namespace, whatever <ns> is called.
    cmd_ns_init() {
      local ns=$1
      modprobe nlmon 2>/dev/null || true
      ip netns del "$ns" 2>/dev/null || true
      ip netns attach "$ns" 1 || die "cannot bind init_net as $ns"
      ip -n "$ns" link del "$IFACE" 2>/dev/null || true
      ip -n "$ns" link add "$IFACE" type nlmon || die "cannot create $IFACE in $ns"
      ip -n "$ns" link set dev "$IFACE" up || die "cannot bring up $IFACE in $ns"
      echo "NLCAP_NS_OK $ns init"
    }

    # ns-del <ns>
    #
    # nlmon0 goes first: for an ns-init namespace, deleting the name only
    # unmounts the bind, and the tap would otherwise outlive the row in
    # init_net. For an ns-add namespace it is gone with the namespace anyway.
    cmd_ns_del() {
      local ns=$1
      stop_held_mroute "$ns"
      stop_held_tun "$ns"
      ip -n "$ns" link del "$IFACE" 2>/dev/null || true
      ip netns del "$ns" 2>/dev/null || true
      echo "NLCAP_NS_DELETED $ns"
    }

    # topo <ns> <subdir> <ip-args...>
    #
    # One piece of topology, recorded in a transcript that ships with the
    # pcaps so they describe their own provenance. A step is allowed to fail
    # and says so in its exit status: `route add ... via inet6` needs RFC 5549
    # support, and a kernel without it should still yield every other fixture.
    # The driver decides whether a given failure matters.
    #
    # THE SUBDIR IS A PARAMETER BECAUSE ONE SHARED TRANSCRIPT WAS WRONG
    #
    # This used to append every namespace's steps to a single $OUT/topology,
    # leaving the driver to copy it into place per capture set with
    # `side <ns> <subdir> topology 'cat /tmp/nlcap/topology'`. That is broken
    # twice over. The copy is self-referential for the clean set, whose subdir
    # is `.`: cmd_side redirects into $OUT/./topology, which IS the file being
    # cat'ed, so the shell truncates it before cat reads a byte. The clean
    # transcript was destroyed, the mesh phase then appended its own steps to
    # the emptied file, and the clean fixtures shipped a provenance record
    # describing a bridge-and-veth topology they were not captured on. A
    # sidecar that confidently describes the wrong thing is worse than a
    # missing one, and nothing about it looks like a failure.
    #
    # Writing to $OUT/$subdir/topology puts each transcript where it belongs
    # on the first pass, so there is no copy to get wrong and no window in
    # which two capture sets share a file.
    #
    # <ns> `-` is the root namespace, as for side. lacp-pair-capture needs it
    # for one kind of step: moving a NIC, which exists only in the root
    # namespace, into the one the capture runs in.
    cmd_topo() {
      local ns=$1 subdir=$2
      shift 2
      mkdir -p "$OUT/$subdir"
      local nsarg=(-n "$ns")
      if [ "$ns" = "-" ]; then
        nsarg=()
      fi
      local rc=0
      ip "''${nsarg[@]}" "$@" 2>/dev/null || rc=$?
      stamp ip
      if [ "$rc" -eq 0 ]; then
        printf 'ok    [%s] ip %s\n' "$ns" "$*" >>"$OUT/$subdir/topology"
        echo "NLCAP_TOPO_OK $*"
        return 0
      fi
      printf 'FAIL  [%s] ip %s\n' "$ns" "$*" >>"$OUT/$subdir/topology"
      echo "NLCAP_TOPO_FAIL $*"
      return 1
    }

    # cap <ns> <subdir> <name> <min-datagrams> <command>
    #
    # <command> is one shell word, run with `sh -c` INSIDE <ns>. A capture
    # that comes in under its floor is retried once and then DISCARDED rather
    # than written, so a short capture cannot silently replace a good fixture.
    cmd_cap() {
      capture "$1" "$2" "$3" "$4" "$5" -
    }

    # capio <ns> <subdir> <name> <min-datagrams> <command> <stdout-name>
    #
    # `cap` plus the generator's stdout, recorded to <stdout-name> in the same
    # directory.
    #
    # THE POINT IS THAT IT IS THE SAME RUN
    #
    # The parity comparator needs both halves of each side: the netlink the
    # tool sent, and what it rendered from the replies. Netlink parity alone
    # is reply-independent - a tool that sends byte-identical requests and then
    # discards every reply is a perfect green on the wire - which is why
    # internal/goipparity compares stdout structurally as well, and why it
    # wants <slug>.<side>.pcap and <slug>.<side>.out to describe ONE
    # invocation.
    #
    # Capturing them separately would mean running the command twice, against
    # a kernel that had moved on in between, so a difference between the pcap
    # and the text would be indistinguishable from a rendering bug. Recording
    # both from one run removes that question rather than bounding it.
    #
    # Writing the file does not pollute the capture: an open/write/close on a
    # tmpfs path produces no netlink traffic, so the window still contains
    # exactly what the tool asked the kernel.
    cmd_capio() {
      local ns=$1 subdir=$2 name=$3 min=$4 command=$5 sout=$6
      if [ "$sout" = "-" ]; then
        die "capio needs a stdout name; use cap to discard stdout"
      fi
      capture "$ns" "$subdir" "$name" "$min" "$command" "$sout"
    }

    # write <ns> <subdir> <name> <min-datagrams> <command>
    #
    # One write row of the link-write corpus: `capio` plus the generator's
    # stderr and exit status, as <name>.out, <name>.err and <name>.rc beside
    # <name>.pcap. The status and stderr are the point: a write row's
    # expected outcome is what the kernel answered, and a rejected write's
    # extack message reaches the operator only on `ip`'s stderr.
    #
    # ONE ATTEMPT, NOT TWO
    #
    # A read can be retried because running it again asks the same question
    # of the same kernel. A write cannot: the first attempt has already
    # changed the namespace, so a second `link add bond0` meets -EEXIST and
    # records a different transaction under the same name. A write that
    # comes in under its floor is discarded and reported, and the driver
    # rebuilds the namespace if it wants another go.
    #
    # THE COMMAND RUNS FROM THE ROW'S OWN DIRECTORY
    #
    # So a relative path in it names a file in the fixture: `ip addr save >
    # ip.save` leaves the saved bytes beside the pcap of the dump that made
    # them, and `ip addr restore < ip.save` reads the copy the row ships.
    # Run from the console's directory, the save would land outside $OUT and
    # never be packed. A plain `ip` write opens no file, so for the link and
    # route rows this changes nothing.
    cmd_write() {
      capture "$1" "$2" "$3" "$4" "$5" "$3.out" write
    }

    # mon <ns> <subdir> <name> <command>
    #
    # One monitor row's side (EG1-T01, docs/netlink/goip-parity-events.md):
    # <command> — an `xtcp2-nl-ipmon …` — run with `sh -c` INSIDE <ns>, its
    # stdout, stderr and exit status recorded to <name>.out, <name>.err and
    # <name>.rc, in the row's own directory as a write row's are.
    #
    # NO PCAP AND NO FLOOR
    #
    # A notification is the point of a monitor row, not pollution, so the
    # pcap the other modes record is not taken at all — the hygiene rule
    # that fails a dump row on a multicast delivery would fail exactly the
    # traffic the row exists to compare. And the until-EREs are the row's
    # own floor: the helper exits 1 when the canary never printed or an ERE
    # never matched, and that rc is what lands in <name>.rc for the
    # comparator, which fails the row on the helper's own complaint rather
    # than on a datagram count nobody can know in advance — the canary
    # retry's count is the race itself.
    #
    # ONE ATTEMPT, AND ALL THREE FILES LAND TOGETHER
    #
    # The write discipline, for the same reasons: the trigger has already
    # changed the namespace, so a retry would meet a different state, and the
    # staged `.new` names move into place only together — a crash between
    # them leaves the row MISSING, which is the failure it is, rather than a
    # text with no status the comparator would have to guess about.
    cmd_mon() {
      local ns=$1 subdir=$2 name=$3 command=$4
      local dir="$OUT/$subdir"
      mkdir -p "$dir"
      local outnew="$dir/.$name.new.out" errnew="$dir/.$name.new.err"
      local rc=0
      ( cd "$dir" && ip netns exec "$ns" sh -c "$command" ) >"$outnew" 2>"$errnew" || rc=$?
      stamp command
      mv -f "$outnew" "$dir/$name.out"
      mv -f "$errnew" "$dir/$name.err"
      echo "$rc" >"$dir/$name.rc"
      echo "NLCAP_MON_OK $subdir/$name rc=$rc stdout=$subdir/$name.out bytes=$(wc -c <"$dir/$name.out")"
      return 0
    }

    # capture — the shared body of cap, capio and write.
    #
    # <sout> is a file name to record the generator's stdout to, or `-` to
    # discard it. <mode> is `write` for cmd_write, which also keeps stderr and
    # the exit status and takes one attempt; anything else is a read. Factored out rather than duplicated because everything that
    # makes a capture correct lives in here: the bind wait, immediate mode, the
    # stop sentinel, the NETLINK_ROUTE filter and the floor. A second copy of
    # that for the parity captures would be a second place for the sentinel
    # logic to drift, and the symptom of drift is an empty pcap that looks
    # like a clean run.
    capture() {
      local ns=$1 subdir=$2 name=$3 min=$4 command=$5 sout=$6 mode=''${7:-read}
      local dir="$OUT/$subdir"

      # A fixture named for one protocol and filtered to another would come
      # back empty or, worse, hold the wrong family's records under the right
      # name. Names outside the netlink_ scheme (a write row's `ip`, a parity
      # row's <slug>.<side>) say nothing about the protocol and are not held.
      case "$name" in
        netlink_"$PROTO_NAME"_*) ;;
        netlink_*) die "fixture $name does not match --proto $PROTO_NAME; want netlink_''${PROTO_NAME}_<what>" ;;
      esac
      mkdir -p "$dir"

      local raw="$dir/.$name.raw.pcap"
      local new="$dir/.$name.new.pcap"
      # Staged under a dot name and moved into place only with the pcap it
      # belongs to. A .out left behind by a discarded attempt would pair a
      # fresh text with a stale or absent capture, and the comparator reads
      # the two as one observation.
      local outnew="$dir/.$name.new.out"
      local errnew="$dir/.$name.new.err"
      local attempt=0 attempts=2 err tp n=0 rc=0 drops
      if [ "$mode" = write ]; then
        attempts=1
      fi

      while [ "$attempt" -lt "$attempts" ]; do
        attempt=$((attempt + 1))
        err="$(mktemp)"
        # --immediate-mode: without it libpcap's TPACKET_V3 ring holds a block
        # for up to its 1000 ms retire timeout, so a low-rate capture is not
        # readable by tcpdump when SIGINT arrives and the pcap comes back
        # empty. See the header - this is the difference between 2 of 18
        # captures passing and all of them passing.
        # -B 32768: a ring of 128 frames, not 8. See the header.
        ip netns exec "$ns" \
          tcpdump -i "$IFACE" -w "$raw" -U -q --immediate-mode -B 32768 >/dev/null 2>"$err" &
        tp=$!

        if ! wait_for_line "$err" "listening on" "$tp"; then
          kill -INT "$tp" 2>/dev/null || true
          wait "$tp" 2>/dev/null || true
          echo "NLCAP_CAP_NOBIND $name attempt=$attempt" >&2
          cat "$err" >&2 || true
          rm -f "$err" "$raw" "$outnew" "$errnew"
          continue
        fi
        stamp tcpdump-start
        # $err stays: tcpdump prints its drop count there on exit.

        # The generator's own status is deliberately ignored: `ip neigh show`
        # on an empty table succeeds, `ip -6 route show` on a v4-only setup
        # succeeds, and a genuine failure shows up as a missed floor below,
        # which is a better signal than a shell exit code.
        #
        # stderr goes to /dev/null in both branches, never into the recorded
        # text. The comparator diffs stdout structurally - line counts and
        # extracted name/CIDR/MAC sets - so a warning on stderr folded into
        # the file would read as a rendered object that the other side lacks.
        #
        # A write keeps both, in separate files, and its status: see cmd_write.
        #
        # Every mode runs in $dir, so a command's relative path names a file
        # beside its captures: a restore row's or a showdump row's
        # `< <slug>.save`.
        rc=0
        if [ "$mode" = write ]; then
          ( cd "$dir" && ip netns exec "$ns" sh -c "$command" ) >"$outnew" 2>"$errnew" || rc=$?
        elif [ "$sout" = "-" ]; then
          ( cd "$dir" && ip netns exec "$ns" sh -c "$command" ) >/dev/null 2>&1 || true
        else
          ( cd "$dir" && ip netns exec "$ns" sh -c "$command" ) >"$outnew" 2>/dev/null || true
        fi
        stamp command

        # Close the window on evidence, not on elapsed time. The sentinel is
        # emitted after the generator has exited, so the ring being FIFO means
        # that once the sentinel is in the file, every datagram the generator
        # provoked is in the file ahead of it. A failure here is reported
        # rather than swallowed: it degrades this attempt to "stop whenever",
        # which is the behavior that produced empty pcaps, so it must not look
        # like a clean run.
        ip netns exec "$ns" sh -c "$SENTINEL_CMD" >/dev/null 2>&1 || true
        if ! wait_for_pkts "$raw" "$SENTINEL_FILTER"; then
          echo "NLCAP_CAP_NOSENTINEL $name attempt=$attempt" >&2
        fi
        stamp sentinel

        kill -INT "$tp" 2>/dev/null || true
        wait "$tp" 2>/dev/null || true
        drops="$(tcpdump_drops "$err")" || drops=unknown
        rm -f "$err"
        stamp tcpdump-stop

        # Filter to the row's protocol (NETLINK_ROUTE unless --proto said
        # otherwise; see PROTOCOLS), which has two jobs: it removes the stop
        # sentinel, and it still asserts that nothing ELSE was on the wire in
        # here.
        #
        # The offset is measured, not assumed. libpcap maps ARPHRD_NETLINK to
        # DLT_NETLINK in cooked mode, so each record carries a 16-byte
        # Linux-SLL header ahead of the nlmsghdr, and a captured first record
        # begins
        #
        #     0004 0338 0000 0000 0000 0000 0000 0000
        #
        # which is sll_pkttype=4 (PACKET_OUTGOING), sll_hatype=0x338
        # (ARPHRD_NETLINK), sll_halen=0, eight address bytes, then
        # sll_protocol at offset 14 (0 here). `ether[N:2]` is a raw offset from the
        # start of the link-layer header, so it reads that field whether the
        # filter is compiled against a live device or a savefile.
        #
        # Note this is a filter, NOT a rescue: a fixture is meant to hold one
        # transaction, so anything it drops other than the sentinel would be a
        # capture-hygiene problem worth knowing about rather than hiding.
        nl_filter "$raw" "$new"
        rm -f "$raw"
        stamp filter

        n="$(pkt_count "$new")"
        stamp count
        # A dropped datagram is a hole in the transaction, wherever it fell,
        # so the attempt is discarded even if it cleared its floor. A write
        # has one attempt and so ends NLCAP_CAP_SHORT.
        if [ "$drops" != 0 ]; then
          rm -f "$new" "$outnew" "$errnew"
          echo "NLCAP_CAP_DROPPED $subdir/$name attempt=$attempt datagrams=$n dropped=$drops" >&2
          continue
        fi
        if [ "$n" -ge "$min" ]; then
          mv -f "$new" "$dir/$name.pcap"
          if [ "$sout" != "-" ]; then
            # Both halves land together or neither does. `mv` after the pcap's
            # mv, so a crash between them leaves a pcap with no text - which
            # the comparator reports as MISSING - rather than a text with no
            # pcap, which it would have to guess about.
            mv -f "$outnew" "$dir/$sout"
            if [ "$mode" = write ]; then
              mv -f "$errnew" "$dir/$name.err"
              echo "$rc" >"$dir/$name.rc"
              echo "NLCAP_WRITE_OK $subdir/$name datagrams=$n floor=$min rc=$rc"
              return 0
            fi
            echo "NLCAP_CAP_OK $subdir/$name datagrams=$n floor=$min stdout=$subdir/$sout bytes=$(wc -c <"$dir/$sout")"
            return 0
          fi
          echo "NLCAP_CAP_OK $subdir/$name datagrams=$n floor=$min"
          return 0
        fi
        rm -f "$new" "$outnew" "$errnew"
        echo "NLCAP_CAP_RETRY $name attempt=$attempt datagrams=$n floor=$min" >&2
      done

      echo "NLCAP_CAP_SHORT $subdir/$name datagrams=$n floor=$min"
      return 1
    }

    # side <ns> <subdir> <name> <command>
    #
    # <ns> may be `-` for the guest's root namespace, which is what `uname`
    # and `ip -V` want.
    cmd_side() {
      local ns=$1 subdir=$2 name=$3 command=$4
      local dir="$OUT/$subdir"
      mkdir -p "$dir"
      if [ "$ns" = "-" ]; then
        sh -c "$command" >"$dir/$name" 2>/dev/null || true
      else
        ip netns exec "$ns" sh -c "$command" >"$dir/$name" 2>/dev/null || true
      fi
      echo "NLCAP_SIDE_OK $subdir/$name bytes=$(wc -c <"$dir/$name")"
    }

    # wait-lacp <ns> <port> <actor-mask> <actor-want> <partner-mask> <partner-want> <timeout-sec>
    #
    # Poll one bond port's LACP state until
    #
    #     (actor & actor-mask) == actor-want && (partner & partner-mask) == partner-want
    #
    # or the deadline passes. The masks and values are the driver's: this
    # knows how to read a port's state, not which state any capture wants.
    #
    # It is the link-write flavor's version of the stop sentinel above. A
    # bond's LACP state is a function of timers - current_while expiry before
    # DEFAULTED, the aggregator wait before ATTACHED, one LACPDU a second each
    # way with lacp_rate fast - so a readback taken after a fixed sleep is a
    # readback of whichever state the race landed on. This closes the window
    # on the state itself.
    #
    # The state is read from SYSFS, not from `ip -d -j link show`, for two
    # reasons. It keeps the poll off the wire: sysfs reads produce no netlink
    # traffic, so a poll can never leak into a capture window. And it is an
    # oracle independent of the thing under test - iproute2 reads
    # IFLA_BOND_SLAVE_AD_PARTNER_OPER_PORT_STATE one byte wide, so on a
    # big-endian guest `ip` would report partner state 0 forever and this
    # would time out on a converged bond (see
    # docs/netlink/upstream/iproute2-bond-partner-state-width.md). sysfs
    # prints the u16 struct field directly.
    #
    # `ip netns exec` remounts /sys for the target namespace, which is what
    # makes /sys/class/net/<port> resolve to that namespace's port.
    cmd_wait_lacp() {
      local ns=$1 port=$2 amask=$3 awant=$4 pmask=$5 pwant=$6 timeout=$7
      local dir="/sys/class/net/$port/bonding_slave"
      local start deadline a p
      start=$(date +%s)
      deadline=$(( start + timeout ))
      a=""
      p=""
      while :; do
        a="$(ip netns exec "$ns" cat "$dir/ad_actor_oper_port_state" 2>/dev/null)" || a=""
        p="$(ip netns exec "$ns" cat "$dir/ad_partner_oper_port_state" 2>/dev/null)" || p=""
        case "$a$p" in
          "" | *[!0-9]*) ;;
          *)
            if [ $(( a & amask )) -eq $(( awant )) ] && [ $(( p & pmask )) -eq $(( pwant )) ]; then
              printf 'NLCAP_LACP_OK %s/%s actor=0x%02x partner=0x%02x elapsed=%ss\n' \
                "$ns" "$port" "$a" "$p" "$(( $(date +%s) - start ))"
              return 0
            fi
            ;;
        esac
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        # 100 ms: the bond's state machines tick every 100 ms
        # (AD_TIMER_INTERVAL), so polling faster cannot see a change sooner.
        sleep 0.1
      done
      echo "NLCAP_LACP_TIMEOUT $ns/$port actor=$a partner=$p want actor&$amask==$awant partner&$pmask==$pwant after ''${timeout}s"
      return 1
    }

    # wait-sysfs <ns> <file> <want> <timeout-sec>
    #
    # Poll one sysfs file in <ns> until its content is exactly <want> or the
    # deadline passes. wait-lacp's sibling for the states the LACP bits do
    # not show: a port that loses carrier keeps the actor and partner state
    # it had (nothing on the carrier-down path rewrites them), so "la2 is out
    # of the aggregate" has to be read from the port's mii_status and slave
    # state instead. Same reasons for sysfs as wait-lacp: no netlink traffic,
    # and no dependence on the decoder under test.
    cmd_wait_sysfs() {
      local ns=$1 file=$2 want=$3 timeout=$4
      local start deadline v
      start=$(date +%s)
      deadline=$(( start + timeout ))
      v=""
      while :; do
        v="$(ip netns exec "$ns" cat "$file" 2>/dev/null)" || v=""
        if [ "$v" = "$want" ]; then
          echo "NLCAP_SYSFS_OK $ns:$file=$v elapsed=$(( $(date +%s) - start ))s"
          return 0
        fi
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        sleep 0.1
      done
      echo "NLCAP_SYSFS_TIMEOUT $ns:$file=$v want $want after ''${timeout}s"
      return 1
    }

    # wait-linkwatch <ns> <timeout-sec>
    #
    # Poll every admin-up link in <ns> until its operstate agrees with its
    # carrier, or the deadline passes. That is the moment linkwatch has run:
    # a reply's IFF_RUNNING is `operstate is UP or UNKNOWN` and IFF_LOWER_UP
    # is the carrier (dev_get_flags), but the operstate follows a carrier
    # change, or a fresh link coming up, only when linkwatch fires, up to a
    # second later. Until then a veth that came up with its peer down has no
    # carrier and operstate UNKNOWN, so it reports RUNNING; afterwards
    # operstate is DOWN and it does not. A capture taken across that edge
    # reads whichever side the race landed on.
    #
    # A link counts as settled when (operstate is up or unknown) == carrier.
    # A down link is skipped: its carrier is not readable. Read from sysfs
    # for wait-lacp's reasons, no netlink traffic and no dependence on the
    # decoder under test. Always polls at least once, so a timeout of 0 is
    # "has it settled now".
    #
    # NLCAP_SYS_CLASS_NET replaces /sys/class/net for
    # nix/checks/nlcap-wait-linkwatch.nix, which builds a fake tree. <ns> `-`
    # is the root namespace, as for wait-addr-flag; that is the only way the
    # check can use it.
    cmd_wait_linkwatch() {
      [ $# -eq 2 ] || die "usage: wait-linkwatch <ns> <timeout-sec>"
      local ns=$1 timeout=$2
      case "$timeout" in "" | *[!0-9]*) die "wait-linkwatch: timeout not a number: $2" ;; esac
      # Milliseconds, not `date +%s`: a whole-second deadline lets a
      # timeout of 1 end after a few milliseconds when it starts late in a
      # second.
      local start deadline pending
      start=$(( $(date +%s%N) / 1000000 ))
      deadline=$(( start + timeout * 1000 ))
      while :; do
        pending="$(linkwatch_pending "$ns")"
        if [ -z "$pending" ]; then
          stamp linkwatch
          echo "NLCAP_LINKWATCH_OK $ns elapsed=$(( ( $(date +%s%N) / 1000000 - start ) / 1000 ))s"
          return 0
        fi
        if [ $(( $(date +%s%N) / 1000000 )) -ge "$deadline" ]; then
          break
        fi
        # 100 ms: linkwatch runs at most once a second for a non-urgent
        # event, so this sees it within a tenth of that.
        sleep 0.1
      done
      stamp linkwatch
      echo "NLCAP_LINKWATCH_TIMEOUT $ns unsettled:$pending after ''${timeout}s"
      return 1
    }

    # linkwatch_pending <ns> - the admin-up links in <ns> whose operstate does
    # not yet agree with their carrier, each as ` name(carrier=C,operstate=S)`.
    # Empty when every link has settled. `ip netns exec` remounts /sys for
    # <ns>, so the paths resolve there. A link that vanishes mid-scan, or
    # whose carrier is unreadable, is skipped rather than counted.
    linkwatch_pending() {
      local ns=$1 dev flags carrier oper running
      local dir=''${NLCAP_SYS_CLASS_NET:-/sys/class/net}
      local run=(ip netns exec "$ns")
      if [ "$ns" = "-" ]; then
        run=()
      fi
      local -a devs
      mapfile -t devs < <("''${run[@]}" ls "$dir")
      for dev in "''${devs[@]}"; do
        flags="$("''${run[@]}" cat "$dir/$dev/flags" 2>/dev/null)" || continue
        case "$flags" in 0x[0-9a-fA-F]*) ;; *) continue ;; esac
        [ $(( flags & 1 )) -eq 1 ] || continue
        carrier="$("''${run[@]}" cat "$dir/$dev/carrier" 2>/dev/null)" || continue
        oper="$("''${run[@]}" cat "$dir/$dev/operstate" 2>/dev/null)" || continue
        case "$oper" in
          up | unknown) running=1 ;;
          *) running=0 ;;
        esac
        if [ "$running" != "$carrier" ]; then
          printf ' %s(carrier=%s,operstate=%s)' "$dev" "$carrier" "$oper"
        fi
      done
    }

    # wait-addr-flag <ns> <dev> <addr32|*> <mask> <want> <timeout-sec>
    #
    # Poll /proc/net/if_inet6 in <ns> until a line for <dev> - and for
    # <addr32>, or any address with `*` - has (flags & mask) == want, or the
    # deadline passes. <mask> and <want> are hex; <addr32> is the file's own
    # form, 32 lowercase hex digits with no colons, which the driver computes
    # (addrtopo::v6hex) so nothing here parses an IPv6 literal.
    #
    # The DAD states' sibling of wait-lacp and wait-sysfs, and /proc for the
    # same two reasons: no netlink traffic, so a poll can never land in a
    # capture window, and no dependence on the decoder under test. The fifth
    # field is `(u8)ifp->flags` (net/ipv6/addrconf.c if6_seq_show), which is
    # exactly the byte that carries TEMPORARY 0x01, OPTIMISTIC 0x04, DADFAILED
    # 0x08 and TENTATIVE 0x40 - every flag a DAD state waits on.
    #
    # Always polls at least once, so a timeout of 0 is "is it true now".
    # Device and address are compared as whole fields: v0 never matches v01.
    #
    # NLCAP_IF_INET6 replaces the path for nix/checks/vm-lib-exp.nix, which
    # has no IPv6 addresses of its own to read. <ns> `-` is the root
    # namespace, as for topo; that is the only way the check can use it.
    cmd_wait_addr_flag() {
      local usage="usage: wait-addr-flag <ns> <dev> <addr32|*> <mask> <want> <timeout-sec>"
      [ $# -eq 6 ] || die "$usage"
      local ns=$1 dev=$2 addr=$3 mask=''${4#0x} want=''${5#0x} timeout=$6
      local file=''${NLCAP_IF_INET6:-/proc/net/if_inet6}
      case "$mask" in "" | *[!0-9a-fA-F]*) die "wait-addr-flag: mask not hex: $4" ;; esac
      case "$want" in "" | *[!0-9a-fA-F]*) die "wait-addr-flag: want not hex: $5" ;; esac
      case "$timeout" in "" | *[!0-9]*) die "wait-addr-flag: timeout not a number: $6" ;; esac
      case "$addr" in
        "*") ;;
        *[!0-9a-f]*) die "wait-addr-flag: address not 32 lowercase hex digits: $addr" ;;
        *) [ "''${#addr}" -eq 32 ] || die "wait-addr-flag: address not 32 lowercase hex digits: $addr" ;;
      esac
      local run=(ip netns exec "$ns")
      if [ "$ns" = "-" ]; then
        run=()
      fi
      local start deadline lines seen a f name
      start=$(date +%s)
      deadline=$(( start + timeout ))
      while :; do
        seen=absent
        lines="$("''${run[@]}" cat "$file" 2>/dev/null)" || lines=""
        while read -r a _ _ _ f name; do
          if [ "$name" != "$dev" ]; then
            continue
          fi
          if [ "$addr" != "*" ] && [ "$a" != "$addr" ]; then
            continue
          fi
          case "$f" in "" | *[!0-9a-fA-F]*) continue ;; esac
          seen="0x$f"
          if [ $(( 16#$f & 16#$mask )) -eq $(( 16#$want )) ]; then
            echo "NLCAP_ADDR_FLAG_OK $ns/$dev $addr flags=$seen elapsed=$(( $(date +%s) - start ))s"
            return 0
          fi
        done <<<"$lines"
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        # 100 ms, as wait-sysfs: DAD's own timer is a second per probe
        # (ND_RETRANS_TIMER, include/net/ndisc.h), so polling faster cannot
        # see a change sooner.
        sleep 0.1
      done
      echo "NLCAP_DAD_TIMEOUT $ns/$dev $addr flags=$seen want flags&0x$mask==0x$want after ''${timeout}s"
      return 1
    }

    # sysctl <ns> <subdir> <key> <value>
    #
    # Write one sysctl inside <ns> and record it in $OUT/<subdir>/topology in
    # topo's format, so a transcript lists every step a state was built from
    # and not only the `ip` ones. The optimistic and temporary address states
    # need it (use_tempaddr, optimistic_dad, dad_transmits); `ip` has no verb
    # for any of them.
    #
    # <key> is dotted, as sysctl(8) takes it, and maps to /proc/sys by
    # turning every dot into a slash - so an interface name with a dot in it
    # (a VLAN like eth0.100) cannot be addressed this way. None of the states
    # use one. Written with `ip netns exec`, which is what makes /proc/sys/net
    # resolve to <ns>'s copy; `-` is the root namespace.
    cmd_sysctl() {
      [ $# -eq 4 ] || die "usage: sysctl <ns> <subdir> <key> <value>"
      local ns=$1 subdir=$2 key=$3 value=$4
      case "$key" in "" | .* | *..* | *[!A-Za-z0-9._-]*) die "sysctl: bad key: $key" ;; esac
      mkdir -p "$OUT/$subdir"
      local run=(ip netns exec "$ns")
      if [ "$ns" = "-" ]; then
        run=()
      fi
      if printf '%s\n' "$value" | "''${run[@]}" tee "/proc/sys/''${key//.//}" >/dev/null 2>&1; then
        printf 'ok    [%s] sysctl %s=%s\n' "$ns" "$key" "$value" >>"$OUT/$subdir/topology"
        echo "NLCAP_SYSCTL_OK $key=$value"
        return 0
      fi
      printf 'FAIL  [%s] sysctl %s=%s\n' "$ns" "$key" "$value" >>"$OUT/$subdir/topology"
      echo "NLCAP_SYSCTL_FAIL $key=$value"
      return 1
    }

    # tcp <ns> <subdir> <server-addr> <client-addr>
    #
    # One TCP connection inside <ns> (xtcp2-nl-tcp, above), so the namespace
    # has tcp_metrics entries for a row to read or delete, recorded in
    # $OUT/<subdir>/topology in topo's format. A pre step: it makes no
    # netlink call, but its place is before the capture window, so the
    # row's stdout holds only `ip`'s. `-` is the root namespace.
    cmd_tcp() {
      [ $# -eq 4 ] || die "usage: tcp <ns> <subdir> <server-addr> <client-addr>"
      local ns=$1 subdir=$2 server=$3 client=$4 out
      mkdir -p "$OUT/$subdir"
      local run=(ip netns exec "$ns")
      if [ "$ns" = "-" ]; then
        run=()
      fi
      if out=$("''${run[@]}" xtcp2-nl-tcp "$server" "$client" 2>&1); then
        printf 'ok    [%s] %s\n' "$ns" "$out" >>"$OUT/$subdir/topology"
        echo "NLCAP_TCP_OK $server $client"
        return 0
      fi
      printf 'FAIL  [%s] tcp %s -> %s: %s\n' "$ns" "$client" "$server" "$out" >>"$OUT/$subdir/topology"
      echo "NLCAP_TCP_FAIL $server $client"
      return 1
    }

    # frames <ns> <subdir> <dev> <count> <bytes>
    #
    # Traffic out of <dev> (xtcp2-nl-frames, above), so its counters hold
    # values a row can compare. A pre step, as tcp is.
    cmd_frames() {
      [ $# -eq 5 ] || die "usage: frames <ns> <subdir> <dev> <count> <bytes>"
      local ns=$1 subdir=$2 out
      shift 2
      mkdir -p "$OUT/$subdir"
      local run=(ip netns exec "$ns")
      if [ "$ns" = "-" ]; then
        run=()
      fi
      if out=$("''${run[@]}" xtcp2-nl-frames "$@" 2>&1); then
        printf 'ok    [%s] %s\n' "$ns" "$out" >>"$OUT/$subdir/topology"
        echo "NLCAP_FRAMES_OK $*"
        return 0
      fi
      printf 'FAIL  [%s] frames %s: %s\n' "$ns" "$*" "$out" >>"$OUT/$subdir/topology"
      echo "NLCAP_FRAMES_FAIL $*"
      return 1
    }

    # hmac <ns> <subdir> <keyid> <algo> <secret>
    #
    # Set one SRv6 HMAC key in <ns>, recorded in $OUT/<subdir>/topology in
    # topo's format; a pre step, as tcp is. `ip sr hmac set` reads the secret
    # with getpass(3), which reads /dev/tty when there is a controlling
    # terminal, and in the guest that is the console the driver types into.
    # setsid gives `ip` no terminal, so getpass reads the secret from stdin.
    # `-` is the root namespace.
    cmd_hmac() {
      [ $# -eq 5 ] || die "usage: hmac <ns> <subdir> <keyid> <algo> <secret>"
      local ns=$1 subdir=$2 keyid=$3 algo=$4 secret=$5 out
      mkdir -p "$OUT/$subdir"
      local ipns=()
      if [ "$ns" != "-" ]; then
        ipns=(-n "$ns")
      fi
      if out=$(printf '%s\n' "$secret" | setsid -w ip "''${ipns[@]}" sr hmac set "$keyid" "$algo" 2>&1); then
        printf 'ok    [%s] sr hmac set %s %s\n' "$ns" "$keyid" "$algo" >>"$OUT/$subdir/topology"
        echo "NLCAP_HMAC_OK $keyid $algo"
        return 0
      fi
      printf 'FAIL  [%s] sr hmac set %s %s: %s\n' "$ns" "$keyid" "$algo" "$out" >>"$OUT/$subdir/topology"
      echo "NLCAP_HMAC_FAIL $keyid $algo"
      return 1
    }

    # modules <subdir> <module>...
    #
    # Load each module in turn and record what was loaded in
    # $OUT/<subdir>/modules, one `<module> loaded|builtin` line each. A module
    # modprobe accepts but /proc/modules does not list is built in, which is
    # still a pass: the kernel has the code either way.
    #
    # A driver calls this once, after every row that existing fixtures came
    # from, and never at boot. A module is kernel-wide: one that creates a
    # per-namespace fallback device (fou, ip6_tunnel, ...) creates it in every
    # namespace, including ones already captured, and loading the tunnel
    # modules at boot was measured to move goip0 from ifindex 3 to 10 (see
    # boot.kernelModules in nix/microvms/mkVm.nix).
    #
    # The first failure stops the load: it prints NLCAP_MOD_FAIL <module>,
    # exits 1 and writes no sidecar, so a sidecar that exists lists every
    # module asked for. Names are what /proc/modules prints, underscores and
    # not dashes, so the loaded check can match them exactly.
    cmd_modules() {
      [ $# -ge 2 ] || die "usage: modules <subdir> <module>..."
      local subdir=$1 mod lines=""
      shift
      for mod in "$@"; do
        case "$mod" in "" | *[!a-z0-9_]*) die "modules: bad module name: $mod" ;; esac
      done
      for mod in "$@"; do
        if ! modprobe "$mod" >/dev/null 2>&1; then
          echo "NLCAP_MOD_FAIL $mod"
          return 1
        fi
        if grep -q "^$mod " /proc/modules; then
          lines+="$mod loaded"$'\n'
        else
          lines+="$mod builtin"$'\n'
        fi
      done
      mkdir -p "$OUT/$subdir"
      printf '%s' "$lines" >"$OUT/$subdir/modules"
      echo "NLCAP_MOD_OK $subdir/modules n=$#"
    }

    # kinds <subdir> <kind>...
    #
    # Probe whether the kernel creates each link kind, and record the answer
    # in $OUT/<subdir>/kinds, one `<kind> ok` or `<kind> refused <stderr>`
    # line each, in argument order (docs/netlink/goip-link-kinds.md,
    # KC0-T01). The sidecar is the evidence for which kinds are in scope.
    #
    # Each kind gets a scratch namespace of its own, holding the lower
    # devices some kinds need (kl, and ka/kb for hsr's two slaves), in which
    # `ip link add k0 type <kind>` runs with the fewest options the kernel
    # accepts (kind_args), then `ip link del k0`. A refusal is evidence, not
    # a failure: the call fails only on a usage error or a bad name.
    cmd_kinds() {
      [ $# -ge 2 ] || die "usage: kinds <subdir> <kind>..."
      local subdir=$1 kind out lines=""
      shift
      for kind in "$@"; do
        case "$kind" in "" | *[!a-z0-9_]*) die "kinds: bad kind name: $kind" ;; esac
      done
      for kind in "$@"; do
        if out=$(kind_probe "$kind" 2>&1); then
          lines+="$kind ok"$'\n'
        else
          lines+="$kind refused ''${out//$'\n'/ }"$'\n'
        fi
      done
      mkdir -p "$OUT/$subdir"
      printf '%s' "$lines" >"$OUT/$subdir/kinds"
      echo "NLCAP_KINDS_OK $subdir/kinds n=$#"
    }

    # kind_args <kind> - what follows `ip link add` for one probe: the
    # options without which the kernel refuses the kind. A tunnel's remote
    # must be nonzero for the tap kinds (ipgre_tap_validate), and ERSPAN
    # needs sequence numbers and a key (erspan_validate); hsr needs both
    # slaves, vrf a table, geneve a remote, bareudp a port and an ethertype,
    # and amt a lower, a local address and, as a gateway, a discovery one.
    kind_args() {
      local v4=(local 192.0.2.1 remote 192.0.2.2) v6=(local 2001:db8::1 remote 2001:db8::2)
      local erspan=(seq key 1 erspan_ver 1 erspan 1)
      case "$1" in
        vlan) echo link kl name k0 type vlan id 10 ;;
        macvlan | macvtap | ipvlan | ipvtap) echo link kl name k0 type "$1" ;;
        vxlan) echo k0 type vxlan id 1 dstport 4789 ;;
        geneve) echo k0 type geneve id 1 remote 192.0.2.2 ;;
        bareudp) echo k0 type bareudp dstport 6635 ethertype ipv4 ;;
        amt) echo k0 type amt mode gateway local 192.0.2.1 discovery 192.0.2.2 dev kl ;;
        gre | gretap | ipip | sit | vti) echo k0 type "$1" "''${v4[@]}" ;;
        erspan) echo k0 type erspan "''${v4[@]}" "''${erspan[@]}" ;;
        ip6gre | ip6gretap | ip6tnl | vti6) echo k0 type "$1" "''${v6[@]}" ;;
        ip6erspan) echo k0 type ip6erspan "''${v6[@]}" "''${erspan[@]}" ;;
        xfrm) echo k0 type xfrm if_id 1 ;;
        hsr) echo k0 type hsr slave1 ka slave2 kb ;;
        vrf) echo k0 type vrf table 10 ;;
        *) echo k0 type "$1" ;;
      esac
    }

    # kind_probe <kind> - one probe in a fresh scratch namespace, which is
    # deleted whatever the outcome. Prints the failing step's stderr.
    kind_probe() {
      local ns=nlcapkinds rc=0 lower args
      ip netns del "$ns" >/dev/null 2>&1 || true
      ip netns add "$ns" || return 1
      for lower in kl ka kb; do
        ip -n "$ns" link add "$lower" type dummy || rc=1
      done
      if [ "$rc" -eq 0 ]; then
        read -r -a args <<<"$(kind_args "$1")"
        if ip -n "$ns" link add "''${args[@]}"; then
          ip -n "$ns" link del k0 || rc=1
        else
          rc=1
        fi
      fi
      ip netns del "$ns" >/dev/null 2>&1 || true
      return "$rc"
    }

    # note <subdir> <text...>
    #
    # One free-text line in $OUT/<subdir>/topology. The driver writes one when
    # it drops a state the kernel would not produce, so the transcript says
    # why a fixture is missing instead of leaving a silent gap.
    cmd_note() {
      [ $# -ge 2 ] || die "usage: note <subdir> <text...>"
      local subdir=$1
      shift
      mkdir -p "$OUT/$subdir"
      printf 'note  %s\n' "$*" >>"$OUT/$subdir/topology"
      echo "NLCAP_NOTE_OK"
    }

    # wait-churn <ns> <ports> <timeout-sec> [none|settled]
    #
    # Poll /proc/net/bonding/bond0 in <ns> until all <ports> ports show both
    # churn machines settled. With `none`, the default, settled is
    # "Churn State: none" (AD_NO_CHURN) on every machine; with `settled` it is
    # anything but "monitoring", so a machine that ended at AD_CHURN
    # ("churned"), as a port whose partner never syncs does, counts too. A port that
    # joins, or comes back from EXPIRED or DEFAULTED, re-arms the machine to
    # MONITOR for AD_CHURN_DETECTION_TIME, 60 s (bond_3ad.c ad_churn_machine),
    # so a capture taken inside that window reads MONITOR and one taken after
    # it reads NO_CHURN, and which one you get depends on how long the run
    # took. Waiting it out makes the field the same on every run. The churn
    # state is in netlink and /proc only, not sysfs; /proc, so nothing here
    # reads it through the decoder under test.
    cmd_wait_churn() {
      local ns=$1 ports=$2 timeout=$3 mode=''${4:-none}
      local start deadline f total settled
      case "$mode" in
        none|settled) ;;
        *) die "wait-churn: mode must be none or settled, not $mode" ;;
      esac
      start=$(date +%s)
      deadline=$(( start + timeout ))
      total=0
      settled=0
      while :; do
        f="$(ip netns exec "$ns" cat /proc/net/bonding/bond0 2>/dev/null)" || f=""
        total=$(printf '%s\n' "$f" | grep -c 'Churn State:' || true)
        if [ "$mode" = none ]; then
          settled=$(printf '%s\n' "$f" | grep -c 'Churn State: none' || true)
        else
          settled=$(printf '%s\n' "$f" | grep 'Churn State:' | grep -vc 'Churn State: monitoring' || true)
        fi
        if [ "$total" -eq $(( 2 * ports )) ] && [ "$settled" -eq "$total" ]; then
          echo "NLCAP_CHURN_OK $ns ports=$ports mode=$mode elapsed=$(( $(date +%s) - start ))s"
          return 0
        fi
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        sleep 0.5
      done
      echo "NLCAP_CHURN_TIMEOUT $ns $settled of $total churn machines settled ($mode), want $(( 2 * ports )), after ''${timeout}s"
      return 1
    }

    # THE RDMA CAPTURES ARE STRACE, NOT NLMON
    #
    # nlmon cannot see NETLINK_RDMA. netlink_filter_tap()
    # (net/netlink/af_netlink.c) mirrors a fixed list of protocols - ROUTE,
    # USERSOCK, SOCK_DIAG, NFLOG, XFRM, FIB_LOOKUP, NETFILTER, GENERIC - and
    # every other protocol is dropped before it reaches a tap, so a tcpdump on
    # nlmon0 around `rdma dev show` records nothing at all. The bytes the tool
    # sent and received are instead taken from its own syscalls: strace's
    # `-e write=all -e read=all` hex-dumps every sendmsg/recvmsg buffer, and
    # pkg/xtcpnl reads those dumps back into datagrams. Same oracle - what
    # iproute2 put on the socket and what the kernel answered - recorded one
    # layer up.
    #
    # `socket` is traced too: it is what ties a file descriptor to
    # NETLINK_RDMA, so a reader can keep that protocol's traffic and nothing
    # else.
    STRACE_ARGS=(-qq -f -e "trace=socket,sendto,sendmsg,recvfrom,recvmsg" -e write=all -e read=all)

    in_ns() {
      local ns=$1
      shift
      if [ "$ns" = "-" ]; then
        "$@"
      else
        ip netns exec "$ns" "$@"
      fi
    }

    # strace <ns> <subdir> <name> <command>
    #
    # One RDMA row: <command> run under strace in <ns> (`-` is the VM's own
    # namespace), recorded as <name>.strace, <name>.out, <name>.err and
    # <name>.rc. One attempt: a read row's outcome, error or not, is the
    # observation.
    cmd_strace() {
      local ns=$1 subdir=$2 name=$3 command=$4
      local dir="$OUT/$subdir" rc=0 n
      mkdir -p "$dir"
      in_ns "$ns" strace "''${STRACE_ARGS[@]}" -o "$dir/$name.strace" \
        sh -c "$command" >"$dir/$name.out" 2>"$dir/$name.err" || rc=$?
      echo "$rc" >"$dir/$name.rc"
      n=$(grep -c 'bytes in buffer' "$dir/$name.strace" || true)
      echo "NLCAP_STRACE_OK $subdir/$name rc=$rc buffers=$n"
    }

    # strace-monitor <ns> <subdir> <name> <trigger> <until>
    #
    # `rdma monitor` under strace while <trigger> runs, stopped once its
    # stdout shows <until>. Both waits are polls on the condition that
    # matters: the trigger starts only once a NETLINK_RDMA socket in the
    # namespace holds group RDMA_NL_GROUP_NOTIFY (4, so bit 0x8 of
    # /proc/net/netlink's Groups column), and the monitor is stopped only once
    # it has printed the last event the trigger provokes. rdma fflushes after
    # every event (rdma/monitor.c), so the line being there means the
    # datagram has been read.
    #
    # The trigger itself is not traced: only the monitor's own socket is the
    # row.
    cmd_strace_monitor() {
      local ns=$1 subdir=$2 name=$3 trigger=$4 until=$5
      local dir="$OUT/$subdir" spid child deadline joined=0 seen=0 rc=0 n
      mkdir -p "$dir"
      # Not through in_ns: a backgrounded function is a subshell, and $! would
      # name it rather than strace. `ip netns exec` execs, so here $! is
      # strace and rdma is its child.
      if [ "$ns" = "-" ]; then
        strace "''${STRACE_ARGS[@]}" -o "$dir/$name.strace" \
          rdma monitor >"$dir/$name.out" 2>"$dir/$name.err" &
      else
        ip netns exec "$ns" strace "''${STRACE_ARGS[@]}" -o "$dir/$name.strace" \
          rdma monitor >"$dir/$name.out" 2>"$dir/$name.err" &
      fi
      spid=$!

      deadline=$(( $(date +%s) + BIND_TIMEOUT ))
      while [ "$(date +%s)" -lt "$deadline" ] && kill -0 "$spid" 2>/dev/null; do
        if in_ns "$ns" cat /proc/net/netlink | grep -Eq '^[0-9a-f]+ +20 +[0-9]+ +[0-9a-f]*[89abcdef]( |$)'; then
          joined=1
          break
        fi
        sleep 0.05
      done

      # A kernel before RDMA_NLDEV_SYS_ATTR_MONITOR_MODE (6.6, say) sends
      # SYS_GET's reply without it, and rdma refuses before joining the group
      # (rdma/monitor.c). That refusal is the row on such a kernel.
      if [ "$joined" -ne 1 ] && ! kill -0 "$spid" 2>/dev/null &&
        grep -qxF "RDMA monitoring is not supported by the kernel" "$dir/$name.err"; then
        wait "$spid" || rc=$?
        echo "$rc" >"$dir/$name.rc"
        echo "NLCAP_MONITOR_UNSUPPORTED $subdir/$name rc=$rc"
        return 0
      fi
      if [ "$joined" -ne 1 ]; then
        echo "NLCAP_MONITOR_NOJOIN $subdir/$name" >&2
      fi

      in_ns "$ns" timeout 20 sh -c "$trigger" >/dev/null 2>&1 || true

      deadline=$(( $(date +%s) + SENTINEL_TIMEOUT ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        if grep -qF "$until" "$dir/$name.out" 2>/dev/null; then
          seen=1
          break
        fi
        sleep 0.05
      done

      # SIGTERM to rdma, not to strace: strace would detach and leave the
      # monitor running. Not SIGINT: a non-interactive shell starts a
      # background job with SIGINT ignored, and exec keeps it ignored, so
      # rdma would never see it. The children are found by parent pid in
      # /proc/*/stat rather than /proc/<pid>/task/<pid>/children, which
      # needs CONFIG_PROC_CHILDREN. The wait is bounded; a monitor that
      # outlives SIGTERM is killed with strace, and the row reports short.
      child=$(awk -v p="$spid" '$4 == p { print $1 }' /proc/[0-9]*/stat 2>/dev/null || true)
      for c in $child; do
        kill -TERM "$c" 2>/dev/null || true
      done
      deadline=$(( $(date +%s) + 5 ))
      while kill -0 "$spid" 2>/dev/null && [ "$(date +%s)" -lt "$deadline" ]; do
        sleep 0.05
      done
      if kill -0 "$spid" 2>/dev/null; then
        echo "NLCAP_MONITOR_KILLED $subdir/$name" >&2
        kill -KILL "$spid" 2>/dev/null || true
        for c in $child; do
          kill -KILL "$c" 2>/dev/null || true
        done
        seen=0
      fi
      wait "$spid" || rc=$?
      echo "$rc" >"$dir/$name.rc"
      n=$(grep -c 'bytes in buffer' "$dir/$name.strace" || true)
      if [ "$joined" -ne 1 ] || [ "$seen" -ne 1 ]; then
        echo "NLCAP_MONITOR_SHORT $subdir/$name joined=$joined seen=$seen buffers=$n"
        return 1
      fi
      echo "NLCAP_STRACE_OK $subdir/$name rc=$rc buffers=$n"
    }

    # wait-rdma-port <ns> <dev/port> <state> <timeout>
    #
    # Polls `rdma link show` until the port reports <state>, so no capture
    # races rxe's port coming up.
    cmd_wait_rdma_port() {
      local ns=$1 link=$2 want=$3 timeout=$4 start deadline v=""
      start=$(date +%s)
      deadline=$(( start + timeout ))
      while :; do
        v="$(in_ns "$ns" rdma link show "$link" 2>/dev/null)" || v=""
        if printf '%s\n' "$v" | grep -q "state $want "; then
          echo "NLCAP_RDMA_PORT_OK $link=$want elapsed=$(( $(date +%s) - start ))s"
          return 0
        fi
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        sleep 0.1
      done
      echo "NLCAP_RDMA_PORT_TIMEOUT $link want $want got: $v"
      return 1
    }

    # RDMA object holders. The RES_* object rows need user-owned QPs, CQs,
    # MRs, PDs, contexts, an SRQ and a CM ID to exist while `rdma res show`
    # runs. rdma-core's pingpong servers allocate all of them before they
    # block waiting for a peer, and an rping server holds a listening CM ID,
    # so each is started with no peer and left waiting. They are not traced:
    # only the `rdma` command of a row is the row.
    #
    # Each holder runs in its own session, so its process group is its pid
    # and one kill reaches everything it started. Their state lives outside
    # $OUT so pack never ships it.
    HOLD=/tmp/nlcap-hold

    # rdma-hold <name> <command>
    cmd_rdma_hold() {
      local name=$1 command=$2
      mkdir -p "$HOLD"
      setsid sh -c "$command" >"$HOLD/$name.log" 2>&1 </dev/null &
      echo "$!" >"$HOLD/$name.pid"
      echo "NLCAP_RDMA_HOLD_STARTED $name pid=$!"
    }

    # rdma-hold-wait <timeout> <resource>=<min>...
    #
    # Polls `rdma res show` until every named resource's count is at least
    # its minimum, so no row races a holder still allocating. The driver
    # waits on each holder before starting the next, which makes the object
    # numbers, a CQN for instance, the same on every run.
    cmd_rdma_hold_wait() {
      local timeout=$1 start deadline v="" r n ok
      shift
      start=$(date +%s)
      deadline=$(( start + timeout ))
      while :; do
        v="$(rdma res show 2>/dev/null)" || v=""
        ok=1
        for r in "$@"; do
          n=$(printf '%s\n' "$v" | sed -n "s/.* ''${r%=*} \([0-9]*\) .*/\1/p")
          if [ -z "$n" ] || [ "$n" -lt "''${r#*=}" ]; then
            ok=0
          fi
        done
        if [ "$ok" -eq 1 ]; then
          echo "NLCAP_RDMA_HOLD_OK elapsed=$(( $(date +%s) - start ))s $v"
          return 0
        fi
        if [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        sleep 0.1
      done
      echo "NLCAP_RDMA_HOLD_TIMEOUT want $* got: $v"
      for r in "$HOLD"/*.log; do
        [ -e "$r" ] && sed "s|^|$(basename "$r" .log): |" "$r"
      done
      return 1
    }

    # rdma-hold-stop
    #
    # SIGTERM to every holder's process group, a bounded wait, then SIGKILL.
    cmd_rdma_hold_stop() {
      local f pid deadline left
      for f in "$HOLD"/*.pid; do
        [ -e "$f" ] || continue
        kill -TERM -- "-$(cat "$f")" 2>/dev/null || true
      done
      deadline=$(( $(date +%s) + 5 ))
      while :; do
        left=0
        for f in "$HOLD"/*.pid; do
          [ -e "$f" ] || continue
          if kill -0 "$(cat "$f")" 2>/dev/null; then
            left=1
          fi
        done
        if [ "$left" -eq 0 ] || [ "$(date +%s)" -ge "$deadline" ]; then
          break
        fi
        sleep 0.05
      done
      for f in "$HOLD"/*.pid; do
        [ -e "$f" ] || continue
        pid=$(cat "$f")
        if kill -0 "$pid" 2>/dev/null; then
          echo "NLCAP_RDMA_HOLD_KILLED $(basename "$f" .pid)" >&2
          kill -KILL -- "-$pid" 2>/dev/null || true
        fi
        rm -f -- "$f"
      done
      echo "NLCAP_RDMA_HOLD_STOPPED"
    }

    # mroute-start <ns> <subdir> <conf-line>
    #
    # A multicast route in <ns> for `ip mroute show` to read (C1-T03,
    # docs/netlink/goip-parity-gaps.md). The kernel keeps an (S,G) entry only
    # while the socket that added it (MRT_INIT) stays open, so smcrouted runs
    # in <ns> until mroute-stop, with <conf-line> as its whole configuration,
    # for example `mroute from v0 source 192.0.2.10 group 239.1.1.1 to v1`.
    # Waits until `ip mroute show` lists the group, so no capture races the
    # daemon's startup; that wait is outside every capture window. One daemon
    # per namespace; its files are under $MHOLD, apart from rdma-hold's.
    MHOLD=/tmp/nlcap-mroute
    cmd_mroute_start() {
      [ $# -eq 3 ] || die "usage: mroute-start <ns> <subdir> <conf-line>"
      local ns=$1 subdir=$2 line=$3 group deadline
      group=$(printf '%s\n' "$line" | sed -n 's/.* group \([0-9.]*\).*/\1/p')
      [ -n "$group" ] || die "mroute-start: no group in: $line"
      mkdir -p "$MHOLD" "$OUT/$subdir"
      printf '%s\n' "$line" >"$MHOLD/$ns.conf"
      setsid ip netns exec "$ns" smcrouted -n -l info -f "$MHOLD/$ns.conf" \
        -u "$MHOLD/$ns.sock" -P "$MHOLD/$ns.daemon.pid" \
        >"$MHOLD/$ns.log" 2>&1 </dev/null &
      echo "$!" >"$MHOLD/$ns.hold"
      deadline=$(( $(date +%s) + 10 ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        if ip -n "$ns" mroute show 2>/dev/null | grep -q "$group"; then
          printf 'ok    [%s] smcrouted: %s\n' "$ns" "$line" >>"$OUT/$subdir/topology"
          echo "NLCAP_MROUTE_OK $ns $group"
          return 0
        fi
        sleep 0.1
      done
      printf 'FAIL  [%s] smcrouted: %s\n' "$ns" "$line" >>"$OUT/$subdir/topology"
      echo "NLCAP_MROUTE_FAIL $ns $group"
      sed 's/^/smcrouted: /' "$MHOLD/$ns.log"
      return 1
    }

    # tunhold <ns> <subdir> <dev> <flags> [xns]
    #
    # One process holding the tun/tap device <dev> open (xtcp2-nl-tunhold),
    # in <ns>, until tunhold-stop or the namespace's next ns-add or ns-del.
    # With xns the holder is in a namespace of its own, on a tap <dev> made
    # there, which `ip tuntap show` matches by name (T22): the corpus's
    # tunXnsFix. Waits for the holder's ready file, so no capture races the
    # attach; that wait is outside every capture window. W8.
    THOLD=/tmp/nlcap-tunhold
    cmd_tunhold() {
      [ $# -eq 4 ] || [ $# -eq 5 ] || die "usage: tunhold <ns> <subdir> <dev> <flags> [xns]"
      local ns=$1 subdir=$2 dev=$3 flags=$4 xns=''${5-} ready deadline
      if [ -n "$xns" ] && [ "$xns" != xns ]; then
        die "tunhold: the fifth word is xns, not $xns"
      fi
      mkdir -p "$THOLD" "$OUT/$subdir"
      ready=$(mktemp "$THOLD/$ns.ready.XXXXXX")
      rm -f -- "$ready"
      if [ -n "$xns" ]; then
        setsid unshare -n xtcp2-nl-tunhold --add "$dev" "$flags" "$ready" \
          >/dev/null 2>&1 </dev/null &
      else
        setsid ip netns exec "$ns" xtcp2-nl-tunhold "$dev" "$flags" "$ready" \
          >/dev/null 2>&1 </dev/null &
      fi
      echo "$!" >>"$THOLD/$ns.pids"
      deadline=$(( $(date +%s) + 10 ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        if [ -s "$ready" ]; then
          rm -f -- "$ready"
          printf 'ok    [%s] tunhold %s %s %s\n' "$ns" "$dev" "$flags" "$xns" >>"$OUT/$subdir/topology"
          echo "NLCAP_TUNHOLD_OK $ns $dev"
          return 0
        fi
        sleep 0.1
      done
      printf 'FAIL  [%s] tunhold %s %s %s\n' "$ns" "$dev" "$flags" "$xns" >>"$OUT/$subdir/topology"
      echo "NLCAP_TUNHOLD_FAIL $ns $dev"
      return 1
    }

    # tunhold-stop [ns] - end tunhold's holders: <ns>'s, or with no <ns>
    # every namespace's, which a `-d` row's first step asks for (the
    # corpus's tunHolderKill), since the /proc walk sees them all.
    cmd_tunhold_stop() {
      [ $# -le 1 ] || die "usage: tunhold-stop [ns]"
      local f pid
      for f in "$THOLD"/''${1:-*}.pids; do
        [ -e "$f" ] || continue
        while read -r pid; do
          kill -KILL -- "-$pid" 2>/dev/null || kill -KILL "$pid" 2>/dev/null || true
        done <"$f"
        rm -f -- "$f"
      done
      echo "NLCAP_TUNHOLD_STOPPED ''${1:-all}"
    }

    # mrt <ns> <subdir> <4|6> <table> <devs> [mfc...]
    #
    # mroute-start's twin for a table smcrouted cannot describe: several
    # VIFs, several (S,G) entries, a numbered table, IPv6. xtcp2-nl-mrt
    # (above), the workbench mroute rows' holder, runs in <ns> with the
    # same arguments until mroute-stop, or the namespace's next ns-add or
    # ns-del, ends it. Waits up to 5 s for its ready file, outside every
    # capture window. It shares mroute-start's hold file, so a namespace
    # holds one table: a second start is refused.
    cmd_mrt() {
      [ $# -ge 5 ] || die "usage: mrt <ns> <subdir> <4|6> <table> <devs> [mfc...]"
      local ns=$1 subdir=$2 deadline
      shift 2
      [ ! -e "$MHOLD/$ns.hold" ] || die "mrt: $ns already holds a table"
      mkdir -p "$MHOLD" "$OUT/$subdir"
      rm -f -- "$MHOLD/$ns.ready"
      setsid ip netns exec "$ns" xtcp2-nl-mrt "$@" "$MHOLD/$ns.ready" \
        >"$MHOLD/$ns.log" 2>&1 </dev/null &
      echo "$!" >"$MHOLD/$ns.hold"
      deadline=$(( $(date +%s) + 5 ))
      while [ "$(date +%s)" -lt "$deadline" ]; do
        if [ -e "$MHOLD/$ns.ready" ]; then
          printf 'ok    [%s] mrt %s\n' "$ns" "$*" >>"$OUT/$subdir/topology"
          echo "NLCAP_MRT_OK $ns $1 $2"
          return 0
        fi
        if ! kill -0 "$(cat "$MHOLD/$ns.hold")" 2>/dev/null; then
          break
        fi
        sleep 0.05
      done
      printf 'FAIL  [%s] mrt %s\n' "$ns" "$*" >>"$OUT/$subdir/topology"
      echo "NLCAP_MRT_FAIL $ns $1 $2"
      sed 's/^/mrt: /' "$MHOLD/$ns.log"
      cmd_mroute_stop "$ns" >/dev/null
      return 1
    }

    # mroute-stop <ns> - stop mroute-start's daemon or mrt's holder; its
    # routes go with it.
    cmd_mroute_stop() {
      [ $# -eq 1 ] || die "usage: mroute-stop <ns>"
      local ns=$1 pid deadline
      [ -e "$MHOLD/$ns.hold" ] || die "mroute-stop: no daemon for $ns"
      pid=$(cat "$MHOLD/$ns.hold")
      kill -TERM -- "-$pid" 2>/dev/null || true
      deadline=$(( $(date +%s) + 5 ))
      while kill -0 "$pid" 2>/dev/null && [ "$(date +%s)" -lt "$deadline" ]; do
        sleep 0.05
      done
      kill -KILL -- "-$pid" 2>/dev/null || true
      rm -f -- "$MHOLD/$ns.hold" "$MHOLD/$ns.conf" "$MHOLD/$ns.sock" "$MHOLD/$ns.daemon.pid" "$MHOLD/$ns.ready"
      echo "NLCAP_MROUTE_STOPPED $ns"
    }

    # rdma-user-cqn <subdir> <row>
    #
    # The number of the first user-owned CQ in a captured `rdma res show cq`
    # row's stdout, so a doit row can name a CQ that exists. Here rather than
    # in the driver because an awk program survives no quoting over the serial
    # console.
    cmd_rdma_user_cqn() {
      local f="$OUT/$1/$2.out" n
      n=$(awk '/ pid /{for(i=1;i<NF;i++) if($i=="cqn"){print $(i+1); exit}}' "$f")
      case "$n" in
        "" | *[!0-9]*)
          echo "NLCAP_RDMA_NO_USER_CQN in $f" >&2
          return 1 ;;
      esac
      echo "$n"
    }

    # dir [subdir]
    #
    # Where captures live, so a driver can hand the path to another program
    # without knowing it. The parity driver needs exactly this: it runs
    # `goip-parity compare -dir <that>` in the guest, and a driver carrying its
    # own copy of `/tmp/nlcap` is one edit away from comparing an empty
    # directory - which, before GOIP_PARITY_NOTHING_COMPARED existed, reported
    # every sentinel green.
    cmd_dir() {
      if [ $# -ge 1 ] && [ -n "$1" ]; then
        echo "$OUT/$1"
      else
        echo "$OUT"
      fi
    }

    # inventory
    #
    # What is about to be shipped, so the driver can assert it got everything
    # rather than trusting the tar.
    cmd_inventory() {
      ( cd "$OUT" && find . -type f | sort | sed 's|^\./||' )
      echo "NLCAP_INVENTORY_OK"
    }

    # tcpdump-drops <stderr-file>
    #
    # tcpdump_drops as a subcommand, for nix/checks/vm-lib-exp.nix, which
    # checks the parse against tcpdump's exit lines with no capture running.
    # Prints the count and exits 0, or exits 1.
    cmd_tcpdump_drops() {
      [ $# -eq 1 ] || die "usage: tcpdump-drops <stderr-file>"
      tcpdump_drops "$1"
    }

    # filter [--proto <name>] <in.pcap> <out.pcap>
    #
    # capture()'s protocol filter as a subcommand, for nix/checks/vm-lib-exp.nix,
    # which runs it on a hand-built savefile of mixed protocols with no
    # capture running. Writes <out.pcap> and prints how many records it kept.
    cmd_filter() {
      [ $# -eq 2 ] || die "usage: filter [--proto route|generic|xfrm|sock_diag] <in.pcap> <out.pcap>"
      nl_filter "$1" "$2"
      pkt_count "$2"
    }

    # pack
    #
    # tar | gzip -n | base64, between sentinels, the same exfil path coverage
    # and the retired nlmon-capture oneshot (V401) used. `gzip -n` omits the
    # mtime so the blob is
    # byte-reproducible for an unchanged capture.
    #
    # base64 is WRAPPED, not `-w0`. The host side reads the console with
    # expect, which matches one whole line at a time against a bounded buffer;
    # a single multi-hundred-kilobyte line would exceed it and be silently
    # truncated. 76 columns is just the conventional width.
    cmd_pack() {
      echo "XTCP2_NLCAP_DUMP_START"
      tar c -C "$OUT" . | gzip -n | base64 -w 76
      echo "XTCP2_NLCAP_DUMP_END"
    }

    if [ $# -lt 1 ]; then
      die "usage: xtcp2-nlcap <ns-add|ns-init|ns-del|topo|cap|capio|write|mon|side|wait-lacp|wait-sysfs|wait-linkwatch|wait-addr-flag|sysctl|tcp|hmac|modules|kinds|note|wait-churn|strace|strace-monitor|wait-rdma-port|rdma-hold|rdma-hold-wait|rdma-hold-stop|rdma-user-cqn|mroute-start|mrt|mroute-stop|tunhold|tunhold-stop|dir|inventory|pack|tcpdump-drops|filter> [--proto route|generic|xfrm|sock_diag] ..."
    fi

    sub=$1
    shift
    # --proto applies to the subcommands that filter a capture, and only to
    # them: anywhere else it would be silently ignored, and a row that thinks
    # it asked for XFRM should not get a NETLINK_ROUTE fixture.
    if [ "''${1-}" = --proto ]; then
      case "$sub" in
        cap | capio | write | filter) ;;
        *) die "--proto applies to cap, capio, write and filter, not $sub" ;;
      esac
      [ $# -ge 2 ] || die "--proto needs a value: route, generic, xfrm or sock_diag"
      set_proto "$2"
      shift 2
    fi
    case "$sub" in
      ns-add)    cmd_ns_add "$@" ;;
      ns-init)   cmd_ns_init "$@" ;;
      ns-del)    cmd_ns_del "$@" ;;
      topo)      cmd_topo "$@" ;;
      cap)       cmd_cap "$@" ;;
      capio)     cmd_capio "$@" ;;
      write)     cmd_write "$@" ;;
      mon)       cmd_mon "$@" ;;
      side)      cmd_side "$@" ;;
      wait-lacp) cmd_wait_lacp "$@" ;;
      wait-sysfs) cmd_wait_sysfs "$@" ;;
      wait-linkwatch) cmd_wait_linkwatch "$@" ;;
      wait-addr-flag) cmd_wait_addr_flag "$@" ;;
      sysctl)    cmd_sysctl "$@" ;;
      tcp)       cmd_tcp "$@" ;;
      frames)    cmd_frames "$@" ;;
      hmac)      cmd_hmac "$@" ;;
      modules)   cmd_modules "$@" ;;
      kinds)     cmd_kinds "$@" ;;
      note)      cmd_note "$@" ;;
      wait-churn) cmd_wait_churn "$@" ;;
      strace)    cmd_strace "$@" ;;
      strace-monitor) cmd_strace_monitor "$@" ;;
      wait-rdma-port) cmd_wait_rdma_port "$@" ;;
      rdma-hold) cmd_rdma_hold "$@" ;;
      rdma-hold-wait) cmd_rdma_hold_wait "$@" ;;
      rdma-hold-stop) cmd_rdma_hold_stop "$@" ;;
      rdma-user-cqn) cmd_rdma_user_cqn "$@" ;;
      mroute-start) cmd_mroute_start "$@" ;;
      mrt)       cmd_mrt "$@" ;;
      mroute-stop) cmd_mroute_stop "$@" ;;
      tunhold)   cmd_tunhold "$@" ;;
      tunhold-stop) cmd_tunhold_stop "$@" ;;
      dir)       cmd_dir "$@" ;;
      inventory) cmd_inventory "$@" ;;
      pack)      cmd_pack "$@" ;;
      tcpdump-drops) cmd_tcpdump_drops "$@" ;;
      filter)    cmd_filter "$@" ;;
      *)         die "unknown subcommand: $sub" ;;
    esac
  '';
}
