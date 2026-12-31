#!/bin/sh
# Run in the guest by the initrd; the run that made the logs had no shebang and no "|| exit 1".
bash /scratch/k2/demo.sh; echo "demo-exit=$?"
cd /scratch/k2/st/net || exit 1
echo "=== l2tp_session_id.sh"
bash l2tp_session_id.sh; echo "l2tp_session_id-exit=$?"
echo "=== delete then add in one batch, 300 times (failures counted)"
ip link set lo up
ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 6000
printf 'l2tp add session tunnel_id 1 session_id 7 peer_session_id 7\n' > /tmp/b0
ip -batch /tmp/b0
printf 'l2tp del session tunnel_id 1 session_id 7\nl2tp add session tunnel_id 1 session_id 7 peer_session_id 7\n' > /tmp/b1
f=0; i=0; while [ $i -lt 300 ]; do ip -batch /tmp/b1 >/dev/null 2>&1 || f=$((f+1)); i=$((i+1)); done; echo "batch failures=$f of 300"
ip l2tp del tunnel tunnel_id 1
echo "=== l2tp.sh"
bash l2tp.sh 2>&1 | grep -E "FAIL|Tests"
