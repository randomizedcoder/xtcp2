# the commands of the commit messages, as written, plus a JSON parse
ip() { $T/ip/ip "$@"; }
ip link set lo up
python3 -c '
import socket
s=socket.socket(); s.bind(("127.0.0.1",5555)); s.listen(1)
c=socket.socket(); c.connect(("127.0.0.1",5555)); a,_=s.accept(); c.send(b"x"*1000); a.recv(2000); c.close(); a.close(); s.close()'
set -x
ip link add vrf1 type vrf table 10
ip -j vrf show vrf1
ip -j vrf show
ip vrf show vrf1
ip -j tcp_metrics show 127.0.0.1
ip -j tcp_metrics show
ip tcp_metrics show 127.0.0.1
ip -j -6 netconf show dev lo
ip -j -6 netconf show
ip -6 netconf show dev lo
set +x
for c in "vrf show vrf1" "tcp_metrics show 127.0.0.1" "-4 netconf show dev lo" "-6 netconf show dev lo"; do
  for o in -j "-j -p"; do ip $o $c | python3 -c 'import json,sys; d=json.load(sys.stdin); print("valid JSON:", type(d).__name__, len(d), sorted(d[0])[:3])' 2>&1 | tail -1; done; done
