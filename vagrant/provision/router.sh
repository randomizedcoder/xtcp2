#!/usr/bin/env bash
# vagrant/provision/router.sh — runs as root inside the ROUTER VM (rt-9-2's
# routed vantage; see the Vagrantfile for why this VM exists). Idempotent:
# `vagrant provision` re-runs it.
#
# This VM forwards; it runs nothing. The scenario (vagrant/lib/ttl.sh) builds
# the netns chain and tears it down — provisioning only carries the sysctls
# and the iptables binary the chain needs, so a rebooted VM is ready without
# a scenario ever having run.
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

# Wait out any in-flight dpkg/apt from a previous (interrupted) provision —
# re-provisioning mid-install fails on the frontend lock otherwise (the
# common.sh pattern).
for _ in $(seq 1 60); do
  if ! fuser /var/lib/dpkg/lock-frontend >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

# SNAT for the per-netns exits (ttl.sh's MASQUERADE rules) — the cloud
# image carries the nft kernel side; the iptables frontend is what the
# builder shells out to. -4 keeps older releases' nft-compat happy.
apt-get install -y -qq iptables

# Forward on boot, both the main namespace and every netns the chain
# creates (default.* seeds new netns interfaces). rp_filter off: the
# chain's paths are symmetric so strict mode would pass, but this is a
# lab router with zero spoofing exposure and one less way for a deep
# reply to vanish for the wrong reason.
cat >/etc/sysctl.d/99-xtcp2-redteam-router.conf <<'EOF'
net.ipv4.ip_forward = 1
net.ipv4.conf.all.rp_filter = 0
net.ipv4.conf.default.rp_filter = 0
EOF
sysctl --system >/dev/null

echo "router.sh: forwarding on, iptables ready"
