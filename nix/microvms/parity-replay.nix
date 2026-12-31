# nix/microvms/parity-replay.nix
#
# xtcp2-parity-replay: run a parity run's own typed commands again, in the
# guest and without the console, in 1 or more copies at once. It measures what
# a guest runner and concurrent workers would gain before either is built
# (docs/netlink/goip-parity-workers.md, phase 0). Times only: nothing here
# compares captures. scripts/goip-parity.exp's --preview drives it.
#
# Each copy has its own network, mount and PID namespaces, /tmp and
# /run/netns, so the names in the commands (goipp, goipw, /tmp/nlcap) don't
# meet. Modules, init_net's sysctls and the kernel's locks stay shared, which
# is what the copies are there to measure.
{ pkgs }:

pkgs.writeShellApplication {
  name = "xtcp2-parity-replay";
  # No iproute2 or helper here: the commands must find the guest's own.
  runtimeInputs = with pkgs; [
    coreutils
    gawk
    util-linux
  ];
  text = ''
    OUT=/run/parity-replay
    usage="usage: xtcp2-parity-replay <list> <vcpus> <copies>"

    # one <list> <n> - one copy. <list> lines are: exit status, tab, command.
    one() {
      local list=$1 n=$2 want cmd rc
      mount -t tmpfs tmpfs /tmp
      mkdir -p /run/netns
      mount -t tmpfs tmpfs /run/netns
      export NLCAP_TIMING=$OUT/$n.stamps
      while IFS=$'\t' read -r want cmd <&3; do
        rc=0
        # The console's shell sets none of this script's strict options.
        ( set +euo pipefail; exec 3<&-; eval "$cmd" ) </dev/null >/dev/null 2>&1 || rc=$?
        if [ "$rc" != "$want" ]; then
          printf '%s\t%s\t%s\n' "$want" "$rc" "$cmd" >>"$OUT/$n.differ"
        fi
      done 3<"$list"
      : >"$OUT/$n.done"
    }

    # cpus <n> - leave CPUs 0 to n-1 online.
    cpus() {
      local f i
      for f in /sys/devices/system/cpu/cpu[1-9]*/online; do
        i=''${f#/sys/devices/system/cpu/cpu}
        i=''${i%/online}
        if [ "$i" -lt "$1" ]; then echo 1 >"$f"; else echo 0 >"$f"; fi
      done
      [ "$(nproc)" -eq "$1" ] || { echo "want $1 CPUs, have $(nproc)" >&2; exit 1; }
    }

    if [ "''${1-}" = --one ]; then
      one "$2" "$3"
      exit 0
    fi
    [ $# -eq 3 ] || { echo "$usage" >&2; exit 2; }
    list=$1 vcpus=$2 copies=$3
    case "$vcpus$copies" in *[!0-9]*) echo "$usage" >&2; exit 2 ;; esac

    cpus "$vcpus"
    rm -rf "$OUT"
    mkdir -p "$OUT"
    pids=()
    start=''${EPOCHREALTIME/[.,]/}
    for n in $(seq "$copies"); do
      unshare --net --mount --pid --fork --kill-child --mount-proc \
        "$0" --one "$list" "$n" </dev/null >"$OUT/$n.log" 2>&1 &
      pids+=($!)
    done
    for p in "''${pids[@]}"; do
      wait "$p" || true
    done
    ms=$(( (''${EPOCHREALTIME/[.,]/} - start) / 1000 ))

    finished=0
    for n in $(seq "$copies"); do
      if [ -e "$OUT/$n.done" ]; then finished=$((finished + 1)); else tail -n 3 "$OUT/$n.log"; fi
      touch "$OUT/$n.differ" "$OUT/$n.stamps"
    done
    echo "GOIP_PARITY_PREVIEW vcpus=$vcpus copies=$copies finished=$finished ms=$ms commands=$(wc -l <"$list") differ=$(cat "$OUT"/*.differ | wc -l) free_mb_after=$(awk '/^MemAvailable/ { print int($2 / 1024) }' /proc/meminfo)"
    # Each phase's mean time per copy, largest first.
    awk -F '\t' -v copies="$copies" '
      FNR == 1 { last = $2 }
      $3 != "start" { sum[$3] += $2 - last }
      { last = $2 }
      END { for (p in sum) printf "  phase %-14s %8.1f s\n", p, sum[p] / copies / 1e6 }
    ' "$OUT"/*.stamps | sort -k3,3nr
    sort "$OUT"/*.differ | uniq -c | sort -rn | awk 'NR <= 15 { print "  differ" $0 }'
    # Deleted namespaces are freed later, by a kernel worker.
    sleep 5
  '';
}
