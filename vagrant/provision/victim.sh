#!/usr/bin/env bash
# vagrant/provision/victim.sh — runs as root inside the victim VM, after
# common.sh. Materializes the "prod host" the scenarios attack:
#
#   1. the catcher (TCP jsonl sink the daemon's -dest tcp: writes into — the
#      RT-11 "records still arriving" assertion consumes it host-side, NOT a
#      daemon gauge, so an attacker who blinds the daemon cannot also forge it)
#   2. the xtcp2 daemon container in the deployment-matrix shape
#   3. the RT-11 work population (tcp_server/tcp_client containers — the
#      non-attacker tenants whose records must keep arriving)
#   4. the co-tenant attacker container at the requested tier
#
# Matrix args come from the Vagrantfile (XTCP2_* env; the scenario apps in
# nix/redteam.nix set and validate them). Idempotent: containers are removed
# and re-created on every provision.
#
# The scenario app scp's the image tarballs to /tmp/xtcp2-redteam/ BEFORE
# `vagrant provision` runs (vagrant/lib/ssh.sh); there is no synced folder
# (the box image ships no rsync), so that scp is the only delivery path.
set -euo pipefail

MODE="$1"
AUTH="$2"
CAPS="$3"
ATTACKER_TIER="$4"
DEST="${5:-tcp}"
ENRICH="${6:-none}"
NOFILE="${7:-default}"
CPUS="${8:-0}"
PPROF="${9:-0}"
MAX_RECORDS="${10:-0}"
SINK_IP="${11:-}"
TCP_WRITE_TIMEOUT="${12:-}"

die() {
  echo "victim.sh: $*" >&2
  exit 1
}

case "$MODE" in
  host | bridge) ;;
  *) die "invalid XTCP2_MODE '$MODE' (want host|bridge)" ;;
esac
case "$AUTH" in
  off | raw | hmac) ;;
  *) die "invalid XTCP2_AUTH '$AUTH' (want off|raw|hmac)" ;;
esac
case "$CAPS" in
  priv | min) ;;
  *) die "invalid XTCP2_CAPS '$CAPS' (want priv|min)" ;;
esac
case "$ATTACKER_TIER" in
  plain | read-cred | privileged | admin) ;;
  *) die "invalid XTCP2_ATTACKER '$ATTACKER_TIER'" ;;
esac
case "$DEST" in
  tcp | s3) ;;
  *) die "invalid XTCP2_DEST '$DEST' (want tcp|s3)" ;;
esac
case "$ENRICH" in
  none | asn | locality) ;;
  *) die "invalid XTCP2_ENRICH '$ENRICH' (want none|asn|locality)" ;;
esac
case "$NOFILE" in
  default) ;;
  "" | *[!0-9]*) die "invalid XTCP2_NOFILE '$NOFILE' (want default or an integer)" ;;
  0 | 1) die "invalid XTCP2_NOFILE '$NOFILE' (want >= 2)" ;;
esac
case "$CPUS" in
  0) ;;
  "" | *[!0-9]*) die "invalid XTCP2_CPUS '$CPUS' (want 0 or an integer)" ;;
esac
case "$PPROF" in
  0 | 1) ;;
  *) die "invalid XTCP2_PPROF '$PPROF' (want 0 or 1)" ;;
esac
case "$MAX_RECORDS" in
  0) ;;
  "" | *[!0-9]*) die "invalid XTCP2_MAX_RECORDS '$MAX_RECORDS' (want 0 = the daemon default, or an integer record budget)" ;;
esac
case "$SINK_IP" in
  "") ;;
  *.*.*.*) ;;
  *) die "invalid XTCP2_SINK_IP '$SINK_IP' (want an IPv4)" ;;
esac
case "$TCP_WRITE_TIMEOUT" in
  "" | 0 | 0s) ;;
  *[!0-9a-z.]*) die "invalid XTCP2_TCP_WRITE_TIMEOUT '$TCP_WRITE_TIMEOUT' (want a Go duration like 5s or 1m, or empty)" ;;
esac

HARNESS_DIR=/home/vagrant/xtcp2-redteam
DAEMON_IMAGE=xtcp2:latest
STRESS_IMAGE=xtcp2-tcp-stress:latest

# Each `docker load` of a rebuilt image leaves the previous layers in
# containerd (reclaimed only by its delayed GC), and 10G disks fill across
# re-provision cycles. Prune first: images with a running container stay.
docker image prune -af >/dev/null

[ -f "$HARNESS_DIR/xtcp2-oci.tar.gz" ] \
  || die "$HARNESS_DIR/xtcp2-oci.tar.gz missing — run via nix run .#redteam-* (it scp's the tarballs before provisioning)"
docker load <"$HARNESS_DIR/xtcp2-oci.tar.gz"
[ -f "$HARNESS_DIR/xtcp2-tcp-stress.tar.gz" ] \
  || die "$HARNESS_DIR/xtcp2-tcp-stress.tar.gz missing — run via nix run .#redteam-*"
docker load <"$HARNESS_DIR/xtcp2-tcp-stress.tar.gz"

# The attacker tools (static ELFs) also unpack on the victim: the co-tenant
# vantage (rt-4-1/rt-4-2) docker-cp's them into the rt-attacker container.
if [ -f "$HARNESS_DIR/xtcp2-redteam-attacker-tools.tar" ]; then
  mkdir -p /opt/xtcp2-redteam
  tar -xf "$HARNESS_DIR/xtcp2-redteam-attacker-tools.tar" -C /opt/xtcp2-redteam
fi

# --- catcher ----------------------------------------------------------------
# socat appends every connection's bytes to records.jsonl. The daemon connects
# from its container netns; host mode dials 127.0.0.1, bridge mode the docker0
# gateway 172.17.0.1 — socat binds 0.0.0.0, so both reach it.
mkdir -p /var/lib/xtcp2-catcher
# The file must exist before the unit starts, and is truncated per provision to
# bound the evidence dir (~60 rows per 2s poll otherwise: 3G/week — that filled
# a 20G disk once already).
: > /var/lib/xtcp2-catcher/records.jsonl
cat >/etc/systemd/system/xtcp2-catcher.service <<'EOF'
[Unit]
Description=xtcp2 redteam catcher (TCP jsonl sink)
After=network.target

[Service]
# SYSTEM:'cat >> file', not OPEN:file: OPEN reads the plain file's EOF
# immediately, so each fork child exits after socat's 0.5s poll timeout and
# the daemon's single-shot TCP connection (pkg/xtcp/destinations_tcp.go dials
# once, never reconnects) lands on a broken pipe within seconds.
ExecStart=/usr/bin/socat TCP-LISTEN:9999,reuseaddr,fork SYSTEM:'cat >> /var/lib/xtcp2-catcher/records.jsonl'
Restart=always

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload

# The catcher is an append-only sink whose growth is linear in the scenario
# window: a 24 h rt-4-6 churn storm writes ~34G / 40M lines of records — the
# soak's first two attempts filled first a 19G, then a 40G victim disk, and
# disk sizing alone chases the growth forever. The trimmer caps the file at
# 4G, in place: every consumer counts lines for growth, none reads
# contents; socat's append fd (O_APPEND) survives truncation and keeps
# writing at the new end. The growth invariant's shrink-aware retry
# (vagrant/lib/invariant.sh) covers a trim landing inside a 6s sample.
#
# The trim loop lives in a standalone script, NOT an inline ExecStart:
# systemd itself expands % and $ in ExecStart lines — attempt 3
# (20261226T052502-6639abe3f-10994) proved it, `stat -c%s` arrived as
# `stat -c/usr/bin/bash` (the %s specifier is the user's shell), stat then
# printed its format string literally, and the size test compared
# "/usr/bin/bash" — the unit ran "active" for 40 minutes past the 4G
# threshold without ever firing. A script file is parsed by bash alone.
cat >/usr/local/bin/xtcp2-catcher-trim.sh <<'EOF'
#!/bin/bash
while sleep 300; do
  s=$(stat -c%s /var/lib/xtcp2-catcher/records.jsonl 2>/dev/null || echo 0)
  if [ "$s" -gt 4294967296 ]; then
    if truncate -s 0 /var/lib/xtcp2-catcher/records.jsonl; then
      logger -t xtcp2-catcher-trim "trimmed ${s} bytes"
    else
      logger -p user.err -t xtcp2-catcher-trim "failed to trim records.jsonl (${s} bytes)"
    fi
  fi
done
EOF
chmod 0755 /usr/local/bin/xtcp2-catcher-trim.sh
cat >/etc/systemd/system/xtcp2-catcher-trim.service <<'EOF'
[Unit]
Description=xtcp2 redteam catcher trimmer (caps records.jsonl at 4G)
After=xtcp2-catcher.service

[Service]
ExecStart=/usr/local/bin/xtcp2-catcher-trim.sh
Restart=always

[Install]
WantedBy=multi-user.target
EOF
# enable, then RESTART: `enable --now` is a no-op on an already-active unit,
# so a rewritten unit/script never takes effect on a re-provision — the l1
# branch test caught exactly that (the service ran the old inline loop while
# the corrected script file sat beside it; no trim until a manual restart).
systemctl enable xtcp2-catcher xtcp2-catcher-trim
systemctl restart xtcp2-catcher xtcp2-catcher-trim

# --- secrets (auth rows) ----------------------------------------------------
mkdir -p /opt/xtcp2-redteam/secrets
if [ "$AUTH" != off ] && [ ! -f /opt/xtcp2-redteam/secrets/read ]; then
  # Generated once per VM, 0400 root-only (the daemon refuses group/other
  # readable credential files with exit 64). Scenarios read them host-side via
  # `vagrant ssh victim -c 'sudo cat …'` when a vantage needs a real token.
  umask 077
  openssl rand -hex 32 >/opt/xtcp2-redteam/secrets/read
  openssl rand -hex 32 >/opt/xtcp2-redteam/secrets/admin
  chmod 0400 /opt/xtcp2-redteam/secrets/read /opt/xtcp2-redteam/secrets/admin
fi

# Debug always requires a credential, including on loopback. In off mode
# give it a separate token so health and gRPC can stay unauthenticated.
if [ "$AUTH" = off ] && [ "$PPROF" = 1 ] && [ ! -f /opt/xtcp2-redteam/debug-token ]; then
  (umask 077; openssl rand -hex 32 >/opt/xtcp2-redteam/debug-token)
  chmod 0400 /opt/xtcp2-redteam/debug-token
fi

# --- in-VM Garage S3 (DEST=s3 only) ---------------------------------------
# The victim's "legit" telemetry sink: a single-node Garage on the host, the
# same shape nix/modules/garage-bucket-bootstrap.nix runs inside the xtcp2
# microvm (creds + bucket names match). Plain http on loopback + the docker0
# gateway — exactly the -s3AllowInsecure local-fixture case S3Endpoint's
# error text describes. rt-3-2's attack redirects the daemon's dest away from
# it; the tier-4 blind assert reads its object count, host-side.
if [ "$DEST" = s3 ]; then
  GARAGE_IMAGE=dxflrs/garage:v2.1.0
  GARAGE_ROOT=/opt/xtcp2-redteam/garage
  rm -rf "$GARAGE_ROOT/meta" "$GARAGE_ROOT/data"
  mkdir -p "$GARAGE_ROOT/meta" "$GARAGE_ROOT/data"
  cat >"$GARAGE_ROOT/garage.toml" <<EOF
metadata_dir = "$GARAGE_ROOT/meta"
data_dir = "$GARAGE_ROOT/data"
db_engine = "lmdb"
# garage v2 dropped replication_mode: single-node = factor 1, consistent.
replication_factor = 1
consistency_mode = "consistent"
rpc_bind_addr = "[::]:3901"
rpc_secret = "7272727272727272727272727272727272727272727272727272727272727272"
[s3_api]
s3_region = "us-east-1"
api_bind_addr = "[::]:3900"
root_domain = ".s3.garage"
[admin]
api_bind_addr = "[::]:3903"
EOF
  docker rm -f rt-garage >/dev/null 2>&1 || true
  docker run -d --name rt-garage \
    -p 3900:3900 \
    -v "$GARAGE_ROOT":/var/lib/garage \
    -v "$GARAGE_ROOT/garage.toml":/etc/garage/garage.toml:ro \
    "$GARAGE_IMAGE" /garage -c /etc/garage/garage.toml server
  for _ in $(seq 1 90); do
    docker exec rt-garage /garage -c /etc/garage/garage.toml status >/dev/null 2>&1 && break
    sleep 1
  done
  docker exec rt-garage /garage -c /etc/garage/garage.toml status >/dev/null 2>&1 \
    || die "garage never answered on RPC after 90 s"
  if docker exec rt-garage /garage -c /etc/garage/garage.toml layout show \
    | grep -qx "Current cluster layout version: 0"; then
    node="$(docker exec rt-garage /garage -c /etc/garage/garage.toml node id -q)"
    docker exec rt-garage /garage -c /etc/garage/garage.toml layout assign -z dc1 -c 1G "${node%@*}"
    docker exec rt-garage /garage -c /etc/garage/garage.toml layout apply --version 1
  fi
  docker exec rt-garage /garage -c /etc/garage/garage.toml key info xtcp2test >/dev/null 2>&1 \
    || docker exec rt-garage /garage -c /etc/garage/garage.toml key import --yes -n xtcp2test GK787463703274657374000000 7874637032746573740000000000000000000000000000000000000000000000
  docker exec rt-garage /garage -c /etc/garage/garage.toml bucket info xtcp2-records >/dev/null 2>&1 \
    || docker exec rt-garage /garage -c /etc/garage/garage.toml bucket create xtcp2-records
  docker exec rt-garage /garage -c /etc/garage/garage.toml bucket allow --read --write --owner xtcp2-records --key xtcp2test
  echo "victim: garage fixture ready (bucket xtcp2-records on :3900)"
fi

# --- daemon container -------------------------------------------------------
NET_ARGS=()
case "$MODE" in
  # host: the TODO-SOON §29 prod shape (build/containers/docker-compose.yml).
  host)
    NET_ARGS=(--network host --pid host --ipc host)
    DEST_ADDR=127.0.0.1
    ;;
  # bridge: ports published on the VM host; the daemon dials the catcher via
  # the docker0 gateway.
  bridge)
    NET_ARGS=(-p 9088:9088 -p 8889:8889)
    DEST_ADDR=172.17.0.1
    ;;
esac

# SINK_IP: move the tcp dest off the gateway onto a dedicated docker0 alias —
# a separate "sibling endpoint on the bridge" (rt-11-5's L2-kill shape: the
# attacker can ARP-blackhole the sink WITHOUT touching the gateway path the
# published metrics/gRPC listeners use; poisoning 172.17.0.1 itself takes
# the docker-proxy replies down with it — measured, probe 2026-11-25).
# 172.17.99.2 sits far from docker's sequential IPAM (.2, .3, ...) so the
# alias cannot collide with a container assignment. The catcher stays
# 0.0.0.0:9999, so it accepts the alias too.
if [ -n "$SINK_IP" ] && [ "$MODE" = bridge ] && [ "$DEST" = tcp ]; then
  if ! ip -4 addr show docker0 | grep -q "$SINK_IP/"; then
    ip addr add "$SINK_IP/16" dev docker0
  fi
  DEST_ADDR="$SINK_IP"
fi

CAP_ARGS=()
case "$CAPS" in
  # priv: docker's defaults DROP NET_ADMIN/SYS_ADMIN — the §29 prod shape
  # (build/containers/docker-compose.yml) adds exactly these three.
  priv)
    CAP_ARGS=(--cap-add=NET_ADMIN --cap-add=SYS_ADMIN --cap-add=SYS_CHROOT)
    ;;
  # min: the daemon's own startup check remediation (pkg/xtcp/init_capabilities.go
  # + the exit-64 text): the recommended AmbientCapabilities set, nothing more.
  # rt-5-4 refines per-feature; this is its Phase 0 baseline row.
  min)
    CAP_ARGS=(
      --cap-drop=ALL
      --cap-add=NET_ADMIN
      --cap-add=SYS_ADMIN
      --cap-add=SYS_PTRACE
      --cap-add=NET_RAW
      --cap-add=SYS_RESOURCE
    )
    ;;
esac

# The image runs xtcp2 -healthcheck as a separate process without the
# daemon's command line. Share the complete LISTENERS setting so both use
# the same endpoint and credential files.
# The daemon (PRs #291/#300) refuses unauthenticated non-loopback TCP
# listeners, so the matrix's AUTH rows are:
#
#   off  — the one legal unauthenticated shape (docs/security.md "listeners"):
#          loopback TCP with auth=disabled. The red-team point of the row: a
#          co-tenant container must NOT be able to reach it (loopback is the
#          host netns' 127.0.0.1, the co-tenant is another netns) → BLOCKED.
#   raw  — the TODO-SOON §29 prod shape: :9088/:8889 inheriting the mounted
#          read/admin token files (an unset mode with a tokenFile is raw).
#          No token → 401 (BLOCKED); a stolen read token → 200 (the
#          read-cred tier's CONFIRMED exposure).
LISTENER_SPECS=()
SECRET_MOUNTS=()
case "$AUTH" in
  off)
    LISTENER_SPECS=(
      "name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:9088,network=tcp,auth=disabled"
      "name=grpc,serves=grpc-read,address=127.0.0.1:8889,network=tcp,auth=disabled"
    )
    ;;
  raw)
    LISTENER_SPECS=(
      "name=prometheus,serves=health+metrics+metrics-detail,address=:9088,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin"
      "name=grpc,serves=grpc-read+grpc-admin,address=:8889,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin"
    )
    SECRET_MOUNTS=(-v /opt/xtcp2-redteam/secrets:/run/secrets:ro)
    ;;
  hmac)
    LISTENER_SPECS=(
      "name=prometheus,serves=health+metrics+metrics-detail,address=:9088,network=tcp,hmacKeyFile=/run/secrets/read,adminHmacKeyFile=/run/secrets/admin"
      "name=grpc,serves=grpc-read+grpc-admin,address=:8889,network=tcp,hmacKeyFile=/run/secrets/read,adminHmacKeyFile=/run/secrets/admin"
    )
    SECRET_MOUNTS=(-v /opt/xtcp2-redteam/secrets:/run/secrets:ro)
    ;;
esac

docker rm -f rt-xtcp2 >/dev/null 2>&1 || true

# dest axis: tcp = the in-VM jsonl catcher (default); s3 = the in-VM Garage
# fixture (the §29 S3 sink shape). The s3 row keeps the flush knobs small and
# jitter-free so objects finalize within one poll — the scenario asserts on
# object counts, not on the 63 MiB / 30m production ceilings.
DEST_ARGS=()
case "$DEST" in
  tcp)
    DEST_ARGS=(-dest "tcp:$DEST_ADDR:9999" -marshal jsonl)
    ;;
  s3)
    DEST_ARGS=(
      -dest "s3parquet:http://$DEST_ADDR:3900"
      -s3Bucket xtcp2-records
      -s3AccessKey GK787463703274657374000000
      -s3SecretKey 7874637032746573740000000000000000000000000000000000000000000000
      -s3AllowInsecure
      -s3FlushInterval 2s
      -s3ParquetFlushBytes 4096
      -s3FlushThresholdJitterPct 0
    )
    ;;
esac

# enrich axis: the ASN artifact path (rt-7-1..3). The artifact dir is
# bind-mounted host-side — the scenario places crafted artifacts there as the
# artifact poisoner (premise A5); -ipmetaCachePath "" keeps the cache publish
# out of the assert surface (one loader, one path). The bootstrap is also a
# bind-mounted file: rt-7-2's same-name swap is exactly the "file-based
# deploy trusts the mount" shape the plan calls out (a Nix deploy pins it at
# build time via nix/ipmeta-bootstrap-lock.json instead).
ENRICH_ARGS=()
ENRICH_MOUNTS=()
case "$ENRICH" in
  asn)
    mkdir -p /var/lib/xtcp2/asn
    ENRICH_ARGS=(
      -enrichAsn
      -asnDbPath /var/lib/xtcp2/asn/current.parquet.zst
      -asnRefreshInterval 5s
      -ipmetaBootstrapPath /var/lib/xtcp2/asn/bootstrap.parquet.zst
      -ipmetaCachePath ""
    )
    ENRICH_MOUNTS=(-v /var/lib/xtcp2/asn:/var/lib/xtcp2/asn)
    ;;
  locality)
    # rt-11-7's parser-corpus axis: with -localityEvents a rtnetlink
    # listener per discovered namespace (links/addresses/routes — NOT
    # neighbors, localityGroups excludes GroupNeigh) runs INSIDE the
    # attacker's own netns, so the pathological-but-legal state it builds
    # flows through ParseRtnetlinkEvent both on every live notification
    # (the localityListener events counter is the exercised proof) and on
    # each localityRefreshInterval re-dump.
    ENRICH_ARGS=(-enrichLocality -localityEvents)
    ;;
esac

# --- FD/CPU deploy limits (Phase 4 knees) ------------------------------------
# NOFILE: default = docker's own (524287 on 24.04 — too wide to walk); an
# integer pins a walkable FD knee (rt-4-1/rt-11-2). CPUS: 0 = unlimited; an
# integer sets --cpus (rt-4-8's cgroup-protection variant).
LIMIT_ARGS=()
if [ "$NOFILE" != default ]; then
  LIMIT_ARGS+=(--ulimit "nofile=$NOFILE:$NOFILE")
fi
if [ "$CPUS" != 0 ]; then
  LIMIT_ARGS+=(--cpus "$CPUS")
fi

# PPROF: 1 = a loopback, token-gated debug listener (pprof) so scenarios can
# assert goroutine counts (rt-4-3/rt-11-3 leak asserts). Loopback-only and
# behind the read token in raw/hmac modes — an observability axis, not a
# surface change: host mode binds the VM's loopback directly, bridge mode
# publishes 127.0.0.1 only.
PPROF_PUBLISH=()
if [ "$PPROF" = 1 ]; then
  case "$AUTH" in
    off)
      LISTENER_SPECS+=("name=debug,serves=debug,address=127.0.0.1:9090,network=tcp,tokenFile=/run/secrets/debug")
      SECRET_MOUNTS=(-v /opt/xtcp2-redteam/debug-token:/run/secrets/debug:ro)
      ;;
    raw)
      LISTENER_SPECS+=("name=debug,serves=debug,address=:9090,network=tcp,tokenFile=/run/secrets/read")
      PPROF_PUBLISH=(-p 127.0.0.1:9090:9090)
      ;;
    hmac)
      LISTENER_SPECS+=("name=debug,serves=debug,address=:9090,network=tcp,hmacKeyFile=/run/secrets/read")
      PPROF_PUBLISH=(-p 127.0.0.1:9090:9090)
      ;;
  esac
fi

LISTENERS=$(IFS=';'; printf '%s' "${LISTENER_SPECS[*]}")

# MAX_RECORDS: 0 = the daemon's own -maxRecordsPerPoll default (1M); an
# integer pins a walkable record budget — rt-11-4's degradation-valve half
# (over the budget, namespaces above their fair share stop asking for
# TIME_WAIT/SYN_RECV, then are port-sampled: xtcp_poll_degraded_total).
MAX_RECORDS_ARGS=()
if [ "$MAX_RECORDS" != 0 ] && [ -n "$MAX_RECORDS" ]; then
  MAX_RECORDS_ARGS=(-maxRecordsPerPoll "$MAX_RECORDS")
fi

# TCP_WRITE_TIMEOUT: empty = the daemon's own 30s default; a duration pins
# the per-write deadline so rt-11-5's fixed variant can watch the deadline
# bound a wedged route (#345).
TCP_WRITE_TIMEOUT_ARGS=()
if [ -n "$TCP_WRITE_TIMEOUT" ] && [ "$TCP_WRITE_TIMEOUT" != 0 ] && [ "$TCP_WRITE_TIMEOUT" != 0s ]; then
  TCP_WRITE_TIMEOUT_ARGS=(-tcpWriteTimeout "$TCP_WRITE_TIMEOUT")
fi

# A redeploy is a fresh daemon startup: the link-monitor baseline in the
# persistent /var/lib/xtcp2 was written by a PREVIOUS image. The #401
# integrity checksum refuses it BY DESIGN — the documented upgrade path
# (docs/security.md: remove the file or `xtcp2ctl link rebaseline`) —
# and the reference daemon would start monitor-down, failing every row's
# healthy-reference leg. Deployment residue, not row state: no row asserts
# the row daemon's baseline COUNT survives a redeploy, and learning mode
# re-establishes one in the first poll cycle.
rm -f /var/lib/xtcp2/link-monitor-baseline.json

docker run -d --name rt-xtcp2 \
  --log-driver json-file --log-opt max-size=100m --log-opt max-file=2 \
  "${NET_ARGS[@]}" \
  "${PPROF_PUBLISH[@]}" \
  "${CAP_ARGS[@]}" \
  "${SECRET_MOUNTS[@]}" \
  -e "LISTENERS=$LISTENERS" \
  "${ENRICH_MOUNTS[@]}" \
  "${LIMIT_ARGS[@]}" \
  -v /var/lib/xtcp2:/var/lib/xtcp2 \
  -v /run/netns:/run/netns:ro,rslave \
  -v /run/docker/netns:/run/docker/netns:ro,rslave \
  --cgroupns=host \
  -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
  "$DAEMON_IMAGE" \
  "${DEST_ARGS[@]}" \
  "${ENRICH_ARGS[@]}" \
  -frequency 2s \
  -timeout 1s \
  "${MAX_RECORDS_ARGS[@]}" \
  "${TCP_WRITE_TIMEOUT_ARGS[@]}" \
  -hostname rt-victim

# --- RT-11 work population -------------------------------------------------
# Two non-attacker tenant containers; their records must keep arriving at the
# catcher within the poll cadence — the pass criterion of every RT-11 attack.
# LOG CAP (measured 2026-11-29): tcp-stress writes NUL bytes to stdout and the
# json-file driver logs them faithfully — two work containers filled the 19G
# disk with 4.0G of NULs each after ~34 scenarios. Nothing reads their docker
# logs; cap them.
for i in 1 2; do
  docker rm -f "rt-work-$i" >/dev/null 2>&1 || true
  docker run -d --name "rt-work-$i" --network bridge \
    --log-driver json-file --log-opt max-size=10m --log-opt max-file=1 \
    -e TCP_MODE=both -e TCP_COUNT=25 -e TCP_SLEEP=5s \
    "$STRESS_IMAGE"
done

# --- co-tenant attacker container ------------------------------------------
# plain: an ordinary container on the default bridge — the RT-11 tier 1
# vantage: reach the host network stack, nothing else. Higher tiers add
# stolen credentials, privileges, the docker socket (Phase 2/5 scenarios).
docker rm -f rt-attacker >/dev/null 2>&1 || true
case "$ATTACKER_TIER" in
  plain)
    docker run -d --name rt-attacker --network bridge \
      ubuntu:24.04 sleep infinity
    ;;
  read-cred)
    docker run -d --name rt-attacker --network bridge \
      -v /opt/xtcp2-redteam/secrets/read:/run/secrets/read:ro \
      ubuntu:24.04 sleep infinity
    ;;
  admin)
    docker run -d --name rt-attacker --network bridge \
      -v /opt/xtcp2-redteam/secrets:/run/secrets:ro \
      ubuntu:24.04 sleep infinity
    ;;
  privileged)
    docker run -d --name rt-attacker --network bridge \
      --privileged --pid host \
      -v /var/run/docker.sock:/var/run/docker.sock \
      -v /opt/xtcp2-redteam/secrets:/run/secrets:ro \
      ubuntu:24.04 sleep infinity
    ;;
esac

# Pre-warm the attack tool so the scenario's docker exec is deterministic.
# The update retries the same transient-mirror corruption the host side does
# (common.sh apt_update): the fresh container's empty lists turn one flaky
# fetch into "Unable to locate package curl" for the rest of the run.
docker exec rt-attacker bash -c 'for i in 1 2 3; do apt-get update -qq && break; sleep 10; done; apt-get install -y -qq curl'

docker ps --format 'table {{.Names}}\t{{.Image}}\t{{.Status}}'
echo "victim: MODE=$MODE AUTH=$AUTH CAPS=$CAPS ATTACKER=$ATTACKER_TIER DEST=$DEST ENRICH=$ENRICH"
