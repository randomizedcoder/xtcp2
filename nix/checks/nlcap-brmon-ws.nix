# nix/checks/nlcap-brmon-ws.nix
#
# Hermetic check for `xtcp2-nl-brmon-ws` (nix/microvms/netlink-capture.nix),
# the helper the brmonitor workbench rows run `bridge monitor` under. It is
# xtcp2-nl-tcmon's helper with another readiness test: the monitor's socket
# is the /proc/net/netlink row whose Inode one of the monitor's own
# descriptors names, whatever its Groups column says, as a `vlan` or `vni`
# monitor binds none and a bare one ~RTMGRP_TC. The fake bridge
# (NLCAP_BRIDGE) "subscribes" by writing its socket line to a fake
# /proc/net/netlink (NLCAP_PROC_NETLINK) and an fd link to a fake
# /proc/<pid>/fd (NLCAP_PROC), "listens" by writing a recvmsg to
# /proc/<pid>/task/<pid>/syscall, and prints what the trigger appends to an
# events file once it listens. Each row asserts the exit status, stdout and
# stderr. Whether bridge behaves as the fake does is what the workbench rows
# themselves record.
{ pkgs }:

let
  nlcap = import ../microvms/netlink-capture.nix { inherit pkgs; };
  fakeBridge = pkgs.writeShellScript "fake-bridge" ''
    # fake-bridge <mode>: vlan | all | dumping | queued | elsewhere |
    # stranger | never | trunc | die
    proc=$NLCAP_PROC_NETLINK
    task=$NLCAP_PROC/$$/task/$$
    fd=$NLCAP_PROC/$$/fd
    # sub <groups> <rmem> <dump> <inode>: a host socket on RTNLGRP_TC's
    # bit and inode 7 that is never the monitor's, then the monitor's line.
    sub() {
      printf 'sk Eth Pid Groups Rmem Wmem Dump Locks Drops Inode\nffff0009 0 999 00000008 0 0 0 2 0 7\nffff0001 0 4242 %s %s 0 %s 2 0 %s\n' "$1" "$2" "$3" "$4" >"$proc"
    }
    # own <inode>: the monitor's descriptor 3 is that socket, as
    # /proc/<pid>/fd shows it, beside a pipe that is not a socket.
    own() {
      mkdir -p "$fd"
      ln -sfn "socket:[$1]" "$fd/3"
      ln -sfn "pipe:[55]" "$fd/1"
    }
    # sys <nr>: the one thread's syscall, as the kernel shows a blocked one.
    sys() {
      mkdir -p "$task"
      echo "$1 0x3 0x7ffc0000 0x0 0x0 0x0 0x0 0x7ffc0000 0x7f0000000000" >"$task/syscall"
    }
    case $1 in
      vlan) own 1234; sub 00000000 0 0 1234; sys 47 ;;
      all) own 1234; sub fffffff7 0 0 1234; sys 47 ;;
      dumping) own 1234; sub 00000000 0 1 1234; sys 47 ;;
      queued) own 1234; sub 00000000 320 0 1234; sys 47 ;;
      elsewhere) own 1234; sub 00000000 0 0 1234; sys 7 ;;
      stranger) own 1234; sub 00000000 0 0 4321; sys 47 ;;
      trunc) own 1234; sub fffffff7 0 0 1234; sys 47 ;;
      never) ;;
      die) echo 'Argument "a" is unknown, try "bridge monitor help".' >&2; exit 255 ;;
    esac
    seen=0
    while :; do
      if [ -f "$EVENTS" ]; then
        # The SIGTERM can land mid-substitution; wc then meets EPIPE.
        n=$(wc -l <"$EVENTS" 2>/dev/null)
        if [ "$n" -gt "$seen" ]; then
          if [ "$1" = trunc ]; then
            echo "Truncated message" >&2
            exit 2
          fi
          tail -n +"$((seen + 1))" "$EVENTS" | head -n "$((n - seen))"
          seen=$n
        fi
      fi
      sleep 0.02
    done
  '';
in
pkgs.runCommand "xtcp2-nlcap-brmon-ws"
  {
    nativeBuildInputs = with pkgs; [
      bash
      coreutils
      gnugrep
      nlcap.brmonws
    ];
  }
  ''
    bash ${pkgs.writeText "brmon-ws-test.bash" ''
      set -u
      fails=0
      work=$(mktemp -d)
      export NLCAP_PROC_NETLINK=$work/netlink NLCAP_PROC=$work/proc NLCAP_RECVMSG_NR=47 \
        NLCAP_BRIDGE=${fakeBridge} EVENTS=$work/events
      out=$work/out
      err=$work/err

      # row <category> <description> <want_rc> <stdout-ERE> <stderr-ERE> <helper args...>
      # An ERE of - wants the stream empty.
      row() {
        local category=$1 desc=$2 want_rc=$3 want_out=$4 want_err=$5 rc ok=1
        shift 5
        : >"$NLCAP_PROC_NETLINK"
        rm -rf "$EVENTS" "$NLCAP_PROC"
        rc=0
        xtcp2-nl-brmon-ws "$@" >"$out" 2>"$err" || rc=$?
        [ "$rc" -eq "$want_rc" ] || ok=0
        if [ "$want_out" = - ]; then [ ! -s "$out" ] || ok=0; else grep -Eq -- "$want_out" "$out" || ok=0; fi
        if [ "$want_err" = - ]; then [ ! -s "$err" ] || ok=0; else grep -Eq -- "$want_err" "$err" || ok=0; fi
        if [ "$ok" -eq 1 ]; then
          echo "ok   $category: $desc (rc=$rc)"
        else
          echo "FAIL $category: $desc: rc=$rc (want $want_rc); stdout (want /$want_out/):"
          cat "$out"
          echo "stderr (want /$want_err/):"
          cat "$err"
          fails=$((fails + 1))
        fi
      }

      row positive "a vlan monitor bound to no group is found by its inode" 0 '^vlan 10 dev p0$' - \
        vlan "echo 'vlan 10 dev p0' >>$EVENTS" '^vlan 10'
      row positive "a bare or all monitor, ~RTMGRP_TC, two events waited for" 0 '^Deleted 00:00:00:00:00:01' - \
        all "echo '00:00:00:00:00:01 dev p0 master br0' >>$EVENTS; echo 'Deleted 00:00:00:00:00:01 dev p0 master br0' >>$EVENTS" '^00:' '^Deleted'
      row negative "a monitor whose link dump never ends is not ready" 1 - 'never finished its link dump' \
        dumping "echo x >>$EVENTS" x
      row boundary "a reply still queued (Rmem 320) is not ready" 1 - 'never finished its link dump' \
        queued "echo x >>$EVENTS" x
      row corner "a monitor blocked in another syscall than recvmsg is not ready" 1 - 'never finished its link dump' \
        elsewhere "echo x >>$EVENTS" x
      row negative "a socket on RTNLGRP_TC's bit that is not the monitor's is not it" 1 - 'never subscribed' \
        stranger "echo x >>$EVENTS" x
      row negative "a monitor that never subscribes" 1 - 'never subscribed' \
        never "echo x >>$EVENTS" x
      row negative "a failing trigger is shown, with its output" 1 - 'the trigger failed: boom' \
        vlan "echo boom; false"
      row negative "an event that never comes" 1 - 'no match for .never' \
        vlan "true" '^never$'
      row boundary "a monitor that ends by itself passes its status on" 2 - '^Truncated message$' \
        trunc "echo big >>$EVENTS" 'Truncated message'
      row boundary "and needs no ERE" 2 - '^Truncated message$' \
        trunc "echo big >>$EVENTS"
      row corner "a monitor refusing its arguments exits with its own status, no complaint" 255 - '^Argument "a" is unknown' \
        die "true"
      row corner "usage: fewer than two arguments" 2 - '^usage: xtcp2-nl-brmon-ws <bridge-args>' monitor

      rm -rf "$work"
      if [ "$fails" -ne 0 ]; then
        echo "$fails row(s) failed"
        exit 1
      fi
    ''}
    touch $out
  ''
