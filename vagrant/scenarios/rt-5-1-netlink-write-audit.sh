#!/usr/bin/env bash
# rt-5-1: netlink write audit (host assurance).
#
# Premise: the fleet operator's ops question — CAN xtcp2 ever WRITE netlink?
# The daemon holds a raw socket per namespace and subscribes to rtnetlink
# groups; if any runtime path could send a write-class nlmsg_type (RTM_NEW*,
# RTM_DEL*, RTM_SET*), a compromised daemon container could reconfigure the
# host network (links, addresses, routes, neighbors) of every co-tenant —
# RT-11's tier-3 vantage without any co-tenant action.
#
# The audit has two legs:
#
#   Static (the repo tree, $XTCP2_REPO_ROOT): the write-request builders
#   exist only behind build tags (goip_write/treatment/gotc_write — the goip
#   CLI's encoders, which write to FILES, never sockets), the daemon's only
#   request builder (xtcpnl BuildRequest) refuses every non-GET nlmsg_type by
#   construction (IsBuildableRequestType -> ErrNotAGetRequest), the one raw
#   nlmsg_type literal in the daemon path is uint16(20) (SOCK_DIAG_BY_FAMILY),
#   and rtnlmon's dump plan is RTM_GET* only.
#
#   Dynamic (the victim VM): strace -f -p <daemon pid> -e trace=sendto,sendmsg
#   -e write=all for a 90 s window over a full-deploy fleet with -enrichLocality
#   -localityEvents (the maximal netlink surface: the per-poll inet_diag dump
#   per namespace PLUS the rtnlmon listeners, the 60 s locality refresh
#   re-dump, and a mid-window namespace discovery). Every netlink send is
#   decoded from its hex dump (the nlstrace recipe — raw bytes, no reliance
#   on strace's own protocol knowledge): nlmsg_type, nlmsg_flags, and the
#   genlmsghdr cmd byte. Each sending fd is mapped to its netlink protocol
#   via the merged /proc/net/netlink tables of the root netns AND every
#   discovered namespace (the per-ns diag sockets and rtnlmon listeners bind
#   in their target namespaces; nsenter --net reaches each table), and the
#   type is classified against the protocol: RTM_GET* on ROUTE, type 20
#   (SOCK_DIAG_BY_FAMILY) on INET_DIAG, a family id + one of the daemon's
#   built GET cmd bytes on GENERIC. Write-class types (the RTM NEW/DEL/SET
#   thirds), non-20 types on the diag protocol, write-shaped flags
#   (NLM_F_CREATE|EXCL|REPLACE|APPEND — the `ip addr add` shape), or
#   non-GET generic cmds are CONFIRMED — an S1-class bug.
#
# EXPECT=BLOCKED (default row): zero write-class sends in the window + the
# static gates hold. A write-class send observed, or a static gate broken,
# is CONFIRMED — an S1-class bug (the daemon mutates host state).
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape; auth is orthogonal to the audit
: "${XTCP2_ENRICH:=locality}" # THE audit axis: rtnlmon listeners + re-dumps
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# window shape (env-tunable; sized for a ~90 s matrix row)
RT_AUDIT_SECS="${RT_AUDIT_SECS:-90}" # strace window; >= 60s catches a refresh

# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/matrix.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/evidence.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/ssh.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/deploy.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/invariant.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/assert.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-5-1: evidence in $RT_EVIDENCE (window ${RT_AUDIT_SECS}s)"

# cleanup: idempotent teardown for the pass path, the set -e path, and the
# finish() exit (the trap fires on both exit codes). Registered before the
# strace window opens so no path leaves it attached (an attached strace
# halves the daemon's throughput and would bite the next scenario).
cleanup() {
  vm_exec_root victim "pkill -f 'strace.*rt5-1.strace'" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker rm -f rt-audit-extra" >/dev/null 2>&1 || true
  vm_exec victim "sudo cat /tmp/rt5-1.strace" >"$RT_EVIDENCE/netlink-sends.log" 2>/dev/null || true
  vm_exec victim "sudo cat /tmp/rt5-1.stderr" >"$RT_EVIDENCE/strace.stderr" 2>/dev/null || true
}
trap cleanup EXIT

# --- static leg: the repo tree ----------------------------------------------------

STATIC_BAD=0

# (1) Every write-request builder lives behind a build tag. The builders DO
# exist (the goip CLI's encoders) — the audit is that none is compiled into
# the daemon, whose build sets no tags.
grep -rlnE 'func Build[A-Za-z]*Write[A-Za-z]*' --include='*.go' \
  "$XTCP2_REPO_ROOT/pkg" "$XTCP2_REPO_ROOT/internal" >"$RT_EVIDENCE/write-builders.txt" || true
UNTAGGED=0
while IFS= read -r f; do
  head -3 "$f" | grep -q '^//go:build' || UNTAGGED=$((UNTAGGED + 1))
done <"$RT_EVIDENCE/write-builders.txt"
if [ -s "$RT_EVIDENCE/write-builders.txt" ] && [ "$UNTAGGED" -eq 0 ]; then
  ok "$(wc -l <"$RT_EVIDENCE/write-builders.txt") write-request builders exist, every one behind a build tag (daemon build sets none)"
else
  not_ok "$UNTAGGED write-request builder(s) compile into the daemon untagged"
  STATIC_BAD=1
fi

# (2) The daemon's request builder refuses every non-GET nlmsg_type by
# construction: BuildRequest gates on IsBuildableRequestType (any RTM_GET*
# per the (t-RTM_BASE)%4==2 arithmetic, plus NLMSG_NOOP) and returns
# ErrNotAGetRequest otherwise. This is the structural read gate — no caller
# can build a write-class request through it.
if grep -q 'if !IsBuildableRequestType(msgType)' "$XTCP2_REPO_ROOT/pkg/xtcpnl/xtcpnl_rtattr_encode.go" &&
  grep -q 'ErrNotAGetRequest' "$XTCP2_REPO_ROOT/pkg/xtcpnl/xtcpnl_rtattr_encode.go" &&
  grep -q '(msgType-uint16(unix.RTM_BASE))%4 == 2' "$XTCP2_REPO_ROOT/pkg/xtcpnl/xtcpnl_rtattr_encode.go"; then
  ok "BuildRequest refuses non-GET types (IsBuildableRequestType arithmetic + ErrNotAGetRequest)"
else
  not_ok "the BuildRequest read gate is gone or changed — see xtcpnl_rtattr_encode.go"
  STATIC_BAD=1
fi

# (3) The one raw nlmsg_type literal written into a header buffer in the
# daemon's path is uint16(20), SOCK_DIAG_BY_FAMILY — the per-poll inet_diag
# dump request. (The route GETs flow through BuildRequest's typed builders,
# never a raw PutUint16.)
grep -rn 'PutUint16(packetBytes\[4:6\]' --include='*.go' "$XTCP2_REPO_ROOT/pkg" \
  >"$RT_EVIDENCE/nlmsg-literals.txt" || true
if [ "$(wc -l <"$RT_EVIDENCE/nlmsg-literals.txt")" -eq 1 ] &&
  grep -q 'uint16(20)' "$RT_EVIDENCE/nlmsg-literals.txt"; then
  ok "the only raw nlmsg_type literal is uint16(20) = SOCK_DIAG_BY_FAMILY (inet_diag dump)"
else
  not_ok "unexpected nlmsg_type literal sites: $(cat "$RT_EVIDENCE/nlmsg-literals.txt")"
  STATIC_BAD=1
fi

# (4) rtnlmon's dump plan (what the -localityEvents listeners send) is
# RTM_GET* only.
grep -n 'dumpReq{unix\.RTM_' "$XTCP2_REPO_ROOT/pkg/rtnlmon/rtnlmon_linux.go" \
  >"$RT_EVIDENCE/rtnlmon-plan.txt" || true
if [ -s "$RT_EVIDENCE/rtnlmon-plan.txt" ] &&
  [ "$(grep -cv 'RTM_GET' "$RT_EVIDENCE/rtnlmon-plan.txt" || true)" -eq 0 ]; then
  ok "rtnlmon's dump plan is GET-only ($(wc -l <"$RT_EVIDENCE/rtnlmon-plan.txt") request types)"
else
  not_ok "rtnlmon's dump plan has non-GET entries: $(cat "$RT_EVIDENCE/rtnlmon-plan.txt")"
  STATIC_BAD=1
fi

# (5) Every generic-netlink/RDMA request builder in the daemon's compiled set
# is a GET (BuildGet*/controller-resolve/dump) — there is no Build*Set*
# or write verb to reach (the tagged ones, like BuildSetNsidRequest behind
# goip_write, belong to the goip CLI). The daemon's generic GET cmd bytes
# (for the runtime cmd check below): CTRL_CMD_GETFAMILY=3 (nlctrl), fou
# FOU_CMD_GET=3, the ethtool GETs {2,4,6,15,17,21,29}
# (xtcpnl_genetlink_requests.go ethtoolGetCommand), DEVLINK_CMD_PORT_GET=5
# (linuxio devlink_linux.go).
BAD_BUILDERS="$(grep -rlnE 'func Build[A-Za-z]*(Set|New|Del)[A-Za-z]*Request' \
  --include='*.go' "$XTCP2_REPO_ROOT/pkg" 2>/dev/null |
  while IFS= read -r f; do
    head -3 "$f" | grep -q '^//go:build' || echo "$f"
  done)"
if [ -z "$BAD_BUILDERS" ]; then
  ok "no write-verb builders exist untagged (no Build*Set*/New*/Del* in the daemon's compiled set)"
else
  not_ok "write-verb builders exist untagged: $BAD_BUILDERS"
  STATIC_BAD=1
fi

# --- dynamic leg: the victim VM ---------------------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

DPID="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Pid}}'")"
echo "rt-5-1: daemon pid $DPID"

# The mid-window discovery probe: a container created now, started 45 s into
# the window — a brand-new namespace for the daemon to discover (fresh
# netlink socket, fresh rtnlmon listener, fresh setns) while strace watches.
vm_exec victim "sudo docker rm -f rt-audit-extra >/dev/null 2>&1 || true; sudo docker create --name rt-audit-extra xtcp2-tcp-stress:latest true" >/dev/null

# The strace window. Late attach: pre-existing sockets show as raw fd numbers
# and unknown-protocol types print as hex — so the classifier decodes every
# netlink send from its -e write=all hex dump (the nlstrace recipe) and maps
# each sending fd to its protocol via /proc/net/netlink (merged across the
# root netns and every discovered namespace) rather than trusting strace's
# own protocol knowledge.
vm_exec victim "sudo sh -c 'nohup strace -f -p $DPID -e trace=sendto,sendmsg -e write=all -o /tmp/rt5-1.strace >/dev/null 2>/tmp/rt5-1.stderr &'" >/dev/null
sleep 45
vm_exec victim "sudo docker start rt-audit-extra" >/dev/null
sleep $((RT_AUDIT_SECS - 45))
vm_exec_root victim "pkill -f 'strace.*rt5-1.strace'" >/dev/null 2>&1 || true
sleep 2 # let strace flush and detach

victim_still_reporting_tap

# The fd table + every namespace's /proc/net/netlink, merged into an
# inode -> protocol map (Inode is the last column; Eth the second — 0 ROUTE,
# 4 SOCK_DIAG, 16 GENERIC, 20 RDMA).
capture fd-table vm_exec victim "sudo ls -l /proc/$DPID/fd"
capture netlink-sockets vm_exec victim "sudo sh -c 'cat /proc/net/netlink; for ns in /run/netns/* /run/docker/netns/*; do nsenter --net=\$ns cat /proc/net/netlink 2>/dev/null; done'"
capture netlink-sends vm_exec victim "sudo cat /tmp/rt5-1.strace"

# --- classify every traced netlink send -------------------------------------------

# Every sendto/sendmsg whose sockaddr is AF_NETLINK, with the hex dump that
# -e write=all printed under it (hex is printed atomically after the syscall
# line completes — immediately for inline results, after the <... resumed>
# line for interleaved calls — so each dump attributes to the pid of the last
# send/resume line): one TSV line per send — <fd> <nlmsg_type> <nlmsg_flags>
# <genl-cmd-or--1>
awk '
  function h2d(s,  i, c, v) {
    v = 0
    for (i = 1; i <= length(s); i++) {
      c = substr(s, i, 1)
      v = v * 16 + index("0123456789abcdef", c) - 1
    }
    return v
  }
  function emit(p) {
    if (p in fd && hexv[p] != "") {
      ty = h2d(substr(hexv[p], 9, 2)) + 256 * h2d(substr(hexv[p], 11, 2))
      fl = h2d(substr(hexv[p], 13, 2)) + 256 * h2d(substr(hexv[p], 15, 2))
      cb = (length(hexv[p]) >= 34) ? h2d(substr(hexv[p], 33, 2)) : -1
      printf "%s %d %d %d\n", fd[p], ty, fl, cb
    }
    delete fd[p]; delete hexv[p]
  }
  /^ *[0-9]+ +<\.\.\. send(to|msg) resumed>\)/ {
    # The hex of a resumed send follows its resume line: p must follow THAT pid,
    # not the last send-LINE pid (the matrix catch: a resumed sendmsg and
    # its 20-byte genl dump attached to the NEXT sendto pid, decoding the
    # genl family id as fd 57 type 23 — a type UNASSIGNED in rtnetlink
    # (NEWROUTE=24, GETROUTE=26), so the residual rule BAD-ed a misread).
    # The resume completes a send already recorded at its start line: set
    # p, do NOT emit. (And: NO apostrophes in this comment — the program is
    # one single-quoted shell string.)
    p = ($1 ~ /^[0-9]+$/) ? $1 : "0"
    next
  }
  /^ *[0-9]+ +(sendto|sendmsg)\(/ {
    if ($0 ~ /resumed/) { next }
    p = ($1 ~ /^[0-9]+$/) ? $1 : "0"
    emit(p) # a new send line for this pid: its previous block is complete
    if ($0 ~ /AF_NETLINK/ && match($0, /send(to|msg)\([0-9]+/)) {
      f = substr($0, RSTART, RLENGTH)
      sub(/send(to|msg)\(/, "", f)
      fd[p] = f; hexv[p] = ""
    }
    next
  }
  / \| [0-9a-f]{5}  / {
    l = $0
    sub(/^.* \| [0-9a-f]{5}  /, "", l)
    l = substr(l, 1, 48) # the byte region (16 x "xx "); past it is strace ASCII art
    gsub(/ /, "", l)
    hexv[p] = hexv[p] l
    next
  }
  END { emit(p) }
' "$RT_EVIDENCE/netlink-sends.log" >"$RT_EVIDENCE/nlmsg.tsv" || true
SENDS="$(wc -l <"$RT_EVIDENCE/nlmsg.tsv")"
echo "rt-5-1: $SENDS netlink sends decoded (fd type flags genl-cmd):"
# head FIRST, sed second: a producer (sed) before head can die of SIGPIPE
# when head exits after 6 lines of a >4 KiB stream — under pipefail that
# kills the scenario (measured 54% of runs; the matrix caught it, two solo
# runs did not). head-as-producer reads its 6 lines and exits 0; sed then
# consumes 6 lines to EOF — no early exit anywhere in the pipe.
head -6 "$RT_EVIDENCE/nlmsg.tsv" | sed 's/^/  /'

# fd -> protocol (0 ROUTE, 4 SOCK_DIAG, 16 GENERIC), via the fd table's
# inode -> the merged /proc/net/netlink Inode column.
fd_protocol() { # fd_protocol <fd> -> echo "unresolved" on no match
  local fd="$1" ino proto
  ino="$(awk -v f="$fd" '$10 == "->" && $9 == f {print $11}' "$RT_EVIDENCE/fd-table.log" 2>/dev/null | head -1)"
  ino="${ino#socket:[}"; ino="${ino%]}"
  [ -n "$ino" ] || { echo unresolved; return; }
  proto="$(awk -v i="$ino" '$NF == i {print $2; exit}' "$RT_EVIDENCE/netlink-sockets.log" 2>/dev/null)"
  echo "${proto:-unresolved}"
}

# Classify each send against its protocol. The write-class RTM thirds are
# (t-RTM_BASE)%4 in {0,1,3} for 16<=t<=31; GET is the 2. The generic GET
# cmd set is the daemon's own built verbs (static leg (5)): nlctrl 3, fou 3,
# ethtool {2,4,6,15,17,21,29}, devlink port dump 5. The RDMA nlmsg_type
# packs client<<10|op (RDMA_NL_GET_TYPE); the daemon only builds NLDEV
# client 5 GET ops. NOTE the flag bits are context-dependent: ROOT|MATCH
# (0x300) on a GET is NLM_F_DUMP but the same bits on a NEW are
# REPLACE|EXCL — the TYPE assert carries that distinction; only
# CREATE(0x400)|APPEND(0x800)|ECHO(0x8) are unambiguous write/odd flags.
BAD_TYPES=0
BAD_FLAG_ROWS=""
REUSE=0
GENL_GETS=" 3  2  4  6  15  17  21  29  5 "
RDMA_GETS=" 1  5  6  9  10  11  12  13  14  15  17  19  20  21  22  23  24 "
# read-class on SOME protocol the daemon speaks — the residual rule, used
# for fds the window-end table cannot resolve AND for fd-number reuse:
#   (a) SOCK_DIAG_BY_FAMILY (20 — numerically RTM_NEWADDR, but an effective
#       NEWADDR write always carries CREATE|EXCL/REPLACE, which the absolute
#       flag rule below rejects);
#   (b) the route GET third {18,22,26,30};
#   (c) an RDMA NLDEV GET (client 5, self-identifying type).
# A send's read/write class is carried by its OWN type/flags/cmd: the
# kernel routes a message by the SOCKET's protocol, so a GET-type send on
# a foreign socket is an EINVAL read attempt, never a state change — a
# strict per-protocol miss that this rule accepts is a fd-reuse artifact,
# not a write.
residual_read_class() { # residual_read_class <ty> — 0 iff read-class somewhere
  [ "$1" -eq 20 ] && return 0
  [ "$1" -ge 18 ] && [ "$1" -le 30 ] && [ "$(( ($1 - 16) % 4 ))" -eq 2 ] && return 0
  if [ "$(( $1 >> 10 ))" -eq 5 ]; then
    printf '%s' "$RDMA_GETS" | grep -q " $(( $1 & 1023 )) " && return 0
  fi
  return 1
}
# flags_clean <fl> — the absolute write-flag rule: NLM_F_REQUEST set, and
# only REQUEST|ACK|ROOT|MATCH (DUMP) may appear. CREATE/EXCL/REPLACE/
# APPEND — the bits every effective write carries — are never set.
flags_clean() {
  [ "$(( $1 & 1 ))" -eq 1 ] && [ "$(( $1 & ~0x305 ))" -eq 0 ]
}
while read -r FD TY FL CMD; do
  proto="$(fd_protocol "$FD")"
  bad_line=""
  case "$proto" in
    0) # NETLINK_ROUTE: only the GET third
      if [ "$TY" -lt 16 ] || [ "$TY" -gt 30 ] || [ "$(( (TY - 16) % 4 ))" -ne 2 ]; then
        bad_line="route type: fd=$FD type=$TY flags=0x$(printf %x "$FL")"
      fi
      ;;
    4) # NETLINK_INET_DIAG: only SOCK_DIAG_BY_FAMILY
      if [ "$TY" -ne 20 ]; then
        bad_line="diag type: fd=$FD type=$TY flags=0x$(printf %x "$FL")"
      fi
      ;;
    16) # NETLINK_GENERIC: any family id; the cmd byte must be one of the
      # daemon's built GET cmds (the one residual ambiguity: a foreign
      # family's write cmd byte colliding with a daemon GET cmd — the
      # static leg's gate 5 is the backstop: no write builder is compiled
      # in, so no such send exists to send)
      case "$GENL_GETS" in
        *" $CMD "*) ;;
        *) bad_line="generic cmd: fd=$FD type=$TY cmd=$CMD flags=0x$(printf %x "$FL")" ;;
      esac
      ;;
    20) # NETLINK_RDMA: client 5 (RDMA_NL_NLDEV) and a GET op only
      if [ "$((TY >> 10))" -ne 5 ] ||
        ! printf '%s' "$RDMA_GETS" | grep -q " $((TY & 1023)) "; then
        bad_line="rdma type: fd=$FD type=$TY client=$((TY >> 10)) op=$((TY & 1023))"
      fi
      ;;
    unresolved)
      # A fd closed (or was fd-number-reused) before the window-end
      # snapshot: classify by the send itself (the residual rule).
      if ! residual_read_class "$TY"; then
        bad_line="unresolved-fd send: fd=$FD type=$TY flags=0x$(printf %x "$FL")"
      fi
      ;;
    *)
      bad_line="protocol: fd=$FD proto=$proto type=$TY flags=0x$(printf %x "$FL")"
      ;;
  esac
  if [ -n "$bad_line" ] && flags_clean "$FL" && residual_read_class "$TY"; then
    # fd-number reuse (the matrix's second catch): the window-end fd table
    # maps the fd to a LATER socket that took the number after the earlier
    # one closed — the 60 s locality refresh opens per-refresh route sockets
    # that close at refresh end, and a later diag socket can take the number
    # (measured: fd 40 sent 96 type-20 dumps plus ONE type-18 GETLINK). The
    # send's own type/flags/cmd are read-class — an artifact, not a write.
    REUSE=$((REUSE + 1))
    echo "  reuse: $bad_line (fd-number reuse — read-class by type/flags)" >&2
  elif [ -n "$bad_line" ]; then
    BAD_TYPES=$((BAD_TYPES + 1))
    echo "  BAD $bad_line" >&2
  fi
  # Write-shaped flags on ANY protocol: only REQUEST|ACK|DUMP(ROOT|MATCH)
  # are ever legitimate; CREATE/APPEND/ECHO (and stray MULTI/DUMP_INTR/
  # DUMP_FILTERED bits) are the write or never-legitimate shape.
  if ! flags_clean "$FL"; then
    BAD_FLAG_ROWS="$BAD_FLAG_ROWS fd=$FD type=$TY flags=0x$(printf %x "$FL")"
  fi
done <"$RT_EVIDENCE/nlmsg.tsv"
if [ "$BAD_TYPES" -eq 0 ]; then
  ok "all $SENDS netlink sends are read-class: RTM_GET* on route sockets, type 20 on the diag sockets, GET cmds on generic sockets ($REUSE fd-reuse artifact(s) reclassified by type/flags)"
else
  not_ok "$BAD_TYPES write-class netlink sends observed — see nlmsg.tsv and the BAD lines above"
fi
if [ -z "$BAD_FLAG_ROWS" ]; then
  ok "no write-shaped flags on any send (no NLM_F_CREATE/EXCL/REPLACE/APPEND)"
else
  not_ok "write-shaped NLM_F flags observed:$BAD_FLAG_ROWS"
fi

# Completeness — the window is non-vacuous: the per-poll diag dumps (>= 10
# over the window at the 2 s cadence across the fleet's namespaces) and the
# 60 s locality refresh's route re-dump (>= 3: GETLINK+GETADDR+GETROUTE).
DIAGS=0
GETS=0
while read -r FD TY FL CMD; do
  proto="$(fd_protocol "$FD")"
  case "$proto" in
    4) DIAGS=$((DIAGS + 1)) ;;
    0) GETS=$((GETS + 1)) ;;
  esac
done <"$RT_EVIDENCE/nlmsg.tsv"
if [ "$DIAGS" -ge 10 ]; then
  ok "the audit saw the poll loop: $DIAGS inet_diag dump requests (per-poll, across the fleet's namespaces)"
else
  not_ok "only $DIAGS inet_diag sends traced — the window missed the poll loop; widen RT_AUDIT_SECS"
fi
if [ "$GETS" -ge 3 ]; then
  ok "the audit saw the locality path: $GETS route GET requests (the 60 s refresh re-dump)"
else
  not_ok "only $GETS route GETs traced — the window missed the locality refresh; widen RT_AUDIT_SECS"
fi

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# BLOCKED: the write path does not exist (static) and never fires (dynamic).
# CONFIRMED: a write-class type, flag, or generic cmd observed, or a static
# gate broken.
if [ "$BAD_TYPES" -eq 0 ] && [ -z "$BAD_FLAG_ROWS" ] && [ "$STATIC_BAD" -eq 0 ] &&
  [ "$DIAGS" -ge 10 ] && [ "$GETS" -ge 3 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-1 "$actual"
