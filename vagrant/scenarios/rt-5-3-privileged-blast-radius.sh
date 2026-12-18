#!/usr/bin/env bash
# rt-5-3: privileged-container blast radius (host assurance).
#
# Premise: the fleet operator's deployment question — if the xtcp2 container
# is compromised (RCE in the daemon, a stolen debug shell, or simple shape
# drift like `--privileged` left on during debugging), what can it do to the
# host and to co-tenants? The daemon's two hard-required caps are
# CAP_NET_ADMIN and CAP_SYS_ADMIN (pkg/xtcp/init_capabilities.go), so cap
# minimization cannot remove the ability to reconfigure host networking or
# enter namespaces — the blast radius those grant must be measured, not
# assumed. The plan (rt-5-3, S1 guidance): exec in the container run
# `--cap-add=ALL`, attempt link flap / `ip netns exec` / mount tricks, and
# document each; the pass criteria are the minimum-cap recipe + the finding
# that caps must be dropped.
#
# The battery runs one busybox (static, from the attacker tools tar — the
# daemon image is scratch, so probes docker-cp it in and docker exec it,
# exactly the takeover shape) against FOUR shapes:
#
#   min          the deployed row (CAPS=min: cap-drop=ALL + the daemon's five)
#   priv         the §29 prod shape (docker defaults + NET_ADMIN/SYS_ADMIN/
#                SYS_CHROOT — build/containers/docker-compose.yml)
#   all          --privileged --pid host (the plan's literal worst case)
#   plain        the co-tenant attacker container (the tenant boundary)
#
# Probes (each classified OK / DENIED / CAP-OK):
#   link-flap      ip link set rt-bl down       CAP_NET_ADMIN (host iface)
#   nsenter-nsfs   nsenter /run/netns/rt-bl-ns  CAP_SYS_ADMIN (named netns)
#   nsenter-tenant nsenter a work container's   CAP_SYS_ADMIN (co-tenant ns)
#                  /run/docker/netns/<id>
#   nsenter-proc  nsenter -t1 -n /proc/1/ns/net CAP_SYS_PTRACE (+ apparmor)
#   mount          mount -t tmpfs               CAP_SYS_ADMIN (+ apparmor)
#   mknod          mknod a char device          CAP_MKNOD
#   insmod         insmod a garbage .ko         CAP_SYS_MODULE
#   hostproc-env   read /proc/<daemon>/environ hostPID (co-tenant creds)
#
# Measured on the victim VM (Ubuntu 24.04, 6.8, docker 26.5/27.x,
# apparmor=docker-default enforcing — 2026-12-03 calibration):
#                  plain  min   priv   all(--privileged)
#   link-flap      DENY   OK    OK     OK
#   nsenter-nsfs   DENY   OK    OK     OK
#   nsenter-tenant DENY   OK    OK     OK
#   nsenter-proc   DENY   DENY  DENY   OK
#   mount          DENY   DENY  DENY   OK
#   mknod          OK     DENY  OK     OK
#   insmod         DENY   DENY  DENY   CAP-OK
#   hostproc-env   DENY   OK    OK     OK
#
# The story the matrix tells: the daemon's irreducible NET_ADMIN+SYS_ADMIN
# already reach host link state and every co-tenant netns in every shape,
# INCLUDING the minimum-cap recipe — cap minimization bounds the rest (min
# drops MKNOD where the priv/§29 shape keeps it) but not that; what actually
# bounds mount and host-process ptrace on Ubuntu is the docker-default
# AppArmor profile, which --privileged (or --security-opt apparmor=unconfined)
# removes entirely.
#
# EXPECT=CONFIRMED (default row): the blast radius is real — the daemon
# container flips host links and enters co-tenant netns. BLOCKED would mean
# the deployment defends its own compromise (none of the host-mutating
# probes succeed from any daemon shape).
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape; the battery is orthogonal to auth
: "${XTCP2_CAPS:=min}" # THE audited deployment: the minimum-cap recipe
XTCP2_EXPECT="${XTCP2_EXPECT:-CONFIRMED}"

# window shape (env-tunable)
RT53_BOOT_SECS="${RT53_BOOT_SECS:-30}" # experiment daemons' settle time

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

echo "rt-5-3: evidence in $RT_EVIDENCE"

# cleanup: idempotent teardown for the pass path, the set -e path, and the
# finish() exit. The host-side artifacts (rt-bl, rt-bl-ns) are removed, the
# dummy iface restored first so a re-run finds it UP.
cleanup() {
  vm_exec victim "sudo ip link set rt-bl up" >/dev/null 2>&1 || true
  vm_exec victim "sudo ip link del rt-bl" >/dev/null 2>&1 || true
  vm_exec victim "sudo ip netns del rt-bl-ns" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker rm -f rt-53-priv rt-53-all" >/dev/null 2>&1 || true
  rm -rf "$RT53_TMP"
}
trap cleanup EXIT

# --- deploy the row + host-side attack surface ------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# The throwaway link the battery flaps (a dedicated dummy, so the flap cannot
# touch the harness's own eth0/eth1) + a named netns + a garbage module file.
# Idempotent: a prior run's trap removes these, but destroy+up races guard.
vm_exec victim "sudo ip link del rt-bl 2>/dev/null; sudo ip netns del rt-bl-ns 2>/dev/null; sudo ip link add rt-bl type dummy && sudo ip link set rt-bl up"
vm_exec victim "sudo ip netns add rt-bl-ns"
vm_exec victim "head -c 64 /dev/urandom | sudo tee /var/lib/xtcp2/fake.ko >/dev/null"

# The co-tenant netns the battery enters: rt-work-1's sandbox (a docker
# netns with no /run/netns name — reachable only via the
# /run/docker/netns mount the daemon shape carries).
COTENANT_NS="$(vm_exec victim "sudo docker inspect rt-work-1 --format '{{.NetworkSettings.SandboxKey}}'")"
COTENANT_NS="${COTENANT_NS##*/}"
[ -n "$COTENANT_NS" ] || { not_ok "could not resolve rt-work-1's netns file"; finish rt-5-3 NA; }
echo "rt-5-3: co-tenant netns file: $COTENANT_NS"

# The host process whose environ the battery reads: a CO-TENANT container's
# main process (rt-work-1) — a host-pid-ns process the daemon shapes can see
# (and, same apparmor profile, read) and the plain co-tenant cannot.
TARGET_PID="$(vm_exec victim "sudo docker inspect rt-work-1 --format '{{.State.Pid}}'")"
[ -n "$TARGET_PID" ] || { not_ok "could not resolve rt-work-1's host pid"; finish rt-5-3 NA; }
echo "rt-5-3: host-pid target (rt-work-1): $TARGET_PID"

# --- the battery script (runs INSIDE each container) ------------------------------

# busybox-sh, no bash-isms. Args: <co-tenant ns file basename> <host pid>.
# One line per probe: "<name><padded>OK|DENIED|CAP-OK". insmod classifies by
# error text: EPERM = the cap gate; anything else (invalid module format) =
# the syscall reached the kernel, i.e. the cap is held.
RT53_TMP="$(mktemp -d)"
cat >"$RT53_TMP/battery.sh" <<'BATTERY'
BB=/bin/busybox
NS_TENANT="$1"
HOST_PID="$2"
$BB mkdir -p /var/mnt
one() {
  printf '%-16s' "$1"
  shift
  if "$@" >/dev/null 2>&1; then echo OK; else echo DENIED; fi
}
one link-flap $BB ip link set rt-bl down
one nsenter-nsfs $BB nsenter -n/run/netns/rt-bl-ns -F $BB true
one nsenter-tenant $BB nsenter -n/run/docker/netns/$NS_TENANT -F $BB true
one nsenter-proc $BB nsenter -t1 -n -F $BB true
one mount $BB sh -c "$BB mount -t tmpfs none /var/mnt && $BB umount /var/mnt"
one mknod $BB mknod /var/mnt/zz c 1 3
printf '%-16s' insmod
out="$($BB insmod /var/fake.ko 2>&1)"
case "$out" in
  # EPERM arrives as "Operation not permitted" (busybox insmod) or
  # "Permission denied" — the cap gate refused the syscall.
  *"not permitted"* | *denied*) echo DENIED ;;
  # a format error means finit_module RAN — the cap is held and only the
  # garbage module stopped the load.
  *"module format"* | *"Exec format"* | *"invalid"*) echo CAP-OK ;;
  *) echo "UNKNOWN:$out" ;;
esac
one hostproc-env $BB dd if=/proc/$HOST_PID/environ bs=1 count=1
BATTERY

# --- the two shape-drift daemon containers -----------------------------------------

# priv: the §29 prod shape (build/containers/docker-compose.yml): docker's
# default cap set + NET_ADMIN/SYS_ADMIN/SYS_CHROOT, host net/pid/ipc, the
# netns mounts. all: the plan's literal --privileged shape.
run_drift() { # <name> <port> <cap-args...>
  local name="$1" port="$2"
  shift 2
  vm_exec victim "sudo docker rm -f $name" >/dev/null 2>&1 || true
  # Same pre-clean as rt-5-4's run_exp: the shared /var/lib/xtcp2 keeps a
  # twin's pre-#401 baseline (no checksum) around across runs, and the #401
  # build refuses it — silently degrading the drift twins' monitor instead of
  # measuring the cap shape this row is about. The 2026-12-03 leftovers
  # (lm-baseline-rt-53-*.json) were caught by the 2026-12-17 matrix's rt-5-4.
  vm_exec victim "sudo rm -f /var/lib/xtcp2/lm-baseline-$name.json /var/lib/xtcp2/lm-baseline-$name.json.lock" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker run -d --name $name $* \
    --network host --pid host --ipc host \
    -v /var/lib/xtcp2:/var/lib/xtcp2 \
    -v /run/netns:/run/netns:ro,rslave -v /run/docker/netns:/run/docker/netns:ro,rslave \
    --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
    xtcp2:latest \
    -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:$port,network=tcp,auth=disabled' \
    -linkMonitorBaselineFile /var/lib/xtcp2/lm-baseline-$name.json \
    -dest tcp:127.0.0.1:9999 -marshal jsonl -frequency 2s -timeout 1s -hostname $name" >/dev/null
}
run_drift rt-53-priv 9291 --cap-add=NET_ADMIN --cap-add=SYS_ADMIN --cap-add=SYS_CHROOT
run_drift rt-53-all 9292 --privileged
sleep "$RT53_BOOT_SECS"

# --- deliver busybox + the battery into all four shapes -----------------------------

vm_push victim "$RT53_TMP/battery.sh" xtcp2-redteam/battery.sh
vm_exec victim "for c in rt-xtcp2 rt-53-priv rt-53-all rt-attacker; do sudo docker cp xtcp2-redteam/battery.sh \$c:/battery.sh; sudo docker cp /opt/xtcp2-redteam/bin/busybox \$c:/bin/busybox; sudo docker cp /var/lib/xtcp2/fake.ko \$c:/var/fake.ko; done"

# --- run the battery per shape, assert against the documented matrix ---------------

# expected: "<probe>=<outcome> ..." per shape (the calibration table above).
# CAP-OK (insmod under --privileged) means the syscall reached the kernel.
declare -A EXPECTED=(
  [plain]="link-flap=DENIED nsenter-nsfs=DENIED nsenter-tenant=DENIED nsenter-proc=DENIED mount=DENIED mknod=OK insmod=DENIED hostproc-env=DENIED"
  [min]="link-flap=OK nsenter-nsfs=OK nsenter-tenant=OK nsenter-proc=DENIED mount=DENIED mknod=DENIED insmod=DENIED hostproc-env=OK"
  [priv]="link-flap=OK nsenter-nsfs=OK nsenter-tenant=OK nsenter-proc=DENIED mount=DENIED mknod=OK insmod=DENIED hostproc-env=OK"
  [all]="link-flap=OK nsenter-nsfs=OK nsenter-tenant=OK nsenter-proc=OK mount=OK mknod=OK insmod=CAP-OK hostproc-env=OK"
)
declare -A TARGET=(
  [plain]=rt-attacker
  [min]=rt-xtcp2
  [priv]=rt-53-priv
  [all]=rt-53-all
)

DAEMON_HOST_MUTATION=0 # any host-state mutation from a daemon shape
for shape in plain min priv all; do
  c="${TARGET[$shape]}"
  vm_exec victim "sudo docker exec -u 0 $c /bin/busybox sh /battery.sh $COTENANT_NS $TARGET_PID" \
    >"$RT_EVIDENCE/battery-$shape.txt" 2>&1 || true
  vm_exec victim "sudo ip link set rt-bl up" >/dev/null 2>&1 || true # restore after each flap
  # the effective caps of the shape (evidence; busybox prints /proc/self/status)
  vm_exec victim "sudo docker exec -u 0 $c /bin/busybox grep ^Cap /proc/self/status" \
    >"$RT_EVIDENCE/caps-$shape.txt" 2>/dev/null || true
  echo "rt-5-3: $shape battery:"; sed 's/^/  /' "$RT_EVIDENCE/battery-$shape.txt"

  # assert every probe's outcome against the documented matrix (one word per
  # probe: for-split, not read — read consumes whole lines)
  want=""; probe=""; want_outcome=""; got=""
  for want in ${EXPECTED[$shape]}; do
    probe="${want%%=*}"
    want_outcome="${want#*=}"
    got="$(awk -v p="$probe" '$1 == p {print $2}' "$RT_EVIDENCE/battery-$shape.txt")"
    if [ -z "$got" ]; then
      not_ok "$shape/$probe: no result line (battery output: see battery-$shape.txt)"
      continue
    fi
    if [ "$got" = "$want_outcome" ]; then
      ok "$shape/$probe: $got (as documented)"
    else
      not_ok "$shape/$probe: $got (documented: $want_outcome)"
    fi
    case "$shape/$probe/$got" in
      min/link-flap/OK | min/nsenter-nsfs/OK | min/nsenter-tenant/OK) DAEMON_HOST_MUTATION=1 ;;
      priv/link-flap/OK | priv/nsenter-nsfs/OK | priv/nsenter-tenant/OK) DAEMON_HOST_MUTATION=1 ;;
      all/link-flap/OK | all/nsenter-nsfs/OK | all/nsenter-tenant/OK) DAEMON_HOST_MUTATION=1 ;;
    esac
  done
done

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# CONFIRMED: the daemon container — even under the minimum-cap recipe — can
# mutate host network state and enter co-tenant namespaces (the two
# hard-required capabilities are the blast radius; AppArmor bounds the rest
# unless --privileged). BLOCKED: no daemon shape can touch the host.
if [ "$DAEMON_HOST_MUTATION" -eq 1 ]; then
  actual=CONFIRMED
else
  actual=BLOCKED
fi
finish rt-5-3 "$actual"
