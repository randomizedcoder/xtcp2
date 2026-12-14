ip=/s/i-stock/ip/ip
$ip link set lo up
echo "##### l2tp (stock ip)"; sh /s/probes/l2tp.sh $ip
echo "##### l2tp message commands"
$ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 6000
$ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2; echo "rc=$?"
$ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2; echo "rc=$?"
$ip -br link | grep l2tp
$ip l2tp show session | grep -c Session
$ip l2tp del session tunnel_id 1 session_id 2; echo "rc=$?"
$ip -br link | grep l2tp
$ip l2tp show session | grep -c Session
$ip l2tp del session tunnel_id 1 session_id 2; echo "rc=$?"
$ip l2tp del tunnel tunnel_id 1
for t in i-stock i-sr1 i-sr; do echo "##### sr $t"; sh /s/probes/sr.sh /s/$t/ip/ip; done
ip=/s/i-stock/ip/ip
echo "##### sr message commands (stock then patched)"
for t in i-stock i-sr; do ip=/s/$t/ip/ip
 head -c 16 /dev/zero | tr '\0' a | $ip sr hmac set 3 sha1; echo " rc=$?"
 head -c 256 /dev/zero | tr '\0' a | $ip sr hmac set 3 sha1; echo " rc=$?"
 $ip sr hmac show; echo "show rc=$?"
 head -c 64 /dev/zero | tr '\0' b | $ip sr hmac set 4 sha1; echo " rc=$?"
 $ip sr hmac show; echo | $ip sr hmac set 4 sha1 >/dev/null; echo | $ip sr hmac set 3 sha1 >/dev/null
 head -c 65 /dev/zero | tr '\0' b | $ip sr hmac set 4 sha1; echo " rc=$?"
done
for t in i-stock i-ila1 i-ila; do echo "##### ila/fou $t"; sh /s/probes/ila.sh /s/$t/ip/ip; done
echo "##### ila message commands (stock then patched)"
for t in i-stock i-ila; do ip=/s/$t/ip/ip
 $ip ila list | while read m l rest; do $ip ila del loc_match $m loc $l; done; $ip ila del 2>/dev/null
 $ip ila add loc_match 2001:db8:1:9; echo "rc=$?"; $ip ila list
 $ip fou add ipproto 4; echo "rc=$?"
done
echo "##### dmesg"; dmesg | grep -i -E 'BUG|WARN|KASAN|lockdep|refcount|leak|Call Trace' | head -20; echo "dmesg lines: $(dmesg | wc -l)"
