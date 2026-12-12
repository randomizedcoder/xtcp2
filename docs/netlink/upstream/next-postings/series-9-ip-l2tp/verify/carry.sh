IP=$1; PY=$2
$IP link set lo up
$IP l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5001 udp_dport 6001
$IP l2tp add session tunnel_id 1 session_id 1 peer_session_id 1 name first0
$IP l2tp add session tunnel_id 1 session_id 2 peer_session_id 2
python3 -I $PY timeout 1 1 500
python3 -I $PY ppp 1 3
$IP l2tp show session
