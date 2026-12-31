# nix/borrir/net.nix
#
# The whole of net/ in one borrIR scan: every protocol family that
# allmodconfig builds on x86-64 (SCTP, MPTCP, TIPC, RDS, netfilter,
# xfrm, wireless, ...). It is inet.nix with a wider scope, so it
# repeats the rows of borrir-inet and of the net/ part of borrir-kernel
# and borrir-nfs; diff against those reports to see what is new.
#
#   nix build .#borrir-net              report: review.txt is the queue
#   nix build .#borrir-net-compile-db   the database, for debugging units
args:
import ./inet.nix (
  args
  // {
    name = "net";
    rootDirs = [ "net" ];
    configSymbols = [
      "INET"
      "IPV6"
      "IP_SCTP"
      "MPTCP"
      "TIPC"
      "RDS"
      "NETFILTER"
      "NF_TABLES"
      "XFRM_USER"
      "AF_RXRPC"
      "SMC"
      "TLS"
      "AF_KCM"
      "OPENVSWITCH"
      "BATMAN_ADV"
      "MAC80211"
      "CFG80211"
      "BT"
      "CAN"
      "VSOCKETS"
      "MCTP"
      "NFC"
      "PHONET"
      "X25"
      "ATM"
      "CEPH_LIB"
      "NET_9P"
      "QRTR"
      "PACKET"
      "UNIX"
      "MPLS"
      "HSR"
      "NET_DSA"
      "IEEE802154"
      "NET_KEY"
      "XDP_SOCKETS"
      "SUNRPC"
    ];
  }
)
