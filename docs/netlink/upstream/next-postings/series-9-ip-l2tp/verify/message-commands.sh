IP=$1; $IP link set lo up
set -x
$IP l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 6000
$IP l2tp add session tunnel_id 1 session_id 1 peer_session_id 1 cookie 0102030405060708
$IP l2tp add session tunnel_id 1 session_id 2 peer_session_id 2
$IP l2tp show session
$IP l2tp add tunnel session tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 6000 session_id 3 peer_session_id 3
echo rc=$?
$IP l2tp show session | grep ^Session
$IP l2tp del tunnel tunnel_id 1 session_id 2
echo rc=$?
$IP l2tp show session | grep ^Session; $IP l2tp show tunnel | grep ^Tunnel
