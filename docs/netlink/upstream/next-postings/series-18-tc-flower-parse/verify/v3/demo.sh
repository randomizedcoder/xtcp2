#!/bin/sh
# demo.sh TREE: the rows for the main posting (MAC addresses, erspan_opts
# without a ':', gtp_opts). Each row: description, expected, got. The
# expected column is what the patched tc does.
TREE="${1:?usage: demo.sh <iproute2 tree>}"
[ -n "${IN_NS:-}" ] || exec env IN_NS=1 unshare -Urmn "$0" "$@"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip" ASAN_OPTIONS=detect_leaks=0
. "$(dirname "$(readlink -f "$0")")/lib.sh"
M=02:00:00:00:00:01
echo "--- MAC address length"
row "a one-byte MAC address is refused" ip "refused" dst_mac aa
row "a five-byte MAC address is refused" ip "refused" dst_mac 02:00:00:00:00
row "a dotted quad as MAC address is refused" ip "refused" dst_mac 1.2.3.4
row "a one-byte src_mac is refused" ip "refused" src_mac aa
row "a one-byte arp_sha is refused" arp "refused" arp_sha aa
row "a one-byte arp_tha is refused" arp "refused" arp_tha aa
row "a one-byte MAC address mask is refused" ip "refused" dst_mac $M/ff
row "a seven-byte MAC address is refused (control)" ip "refused" dst_mac 02:00:00:00:00:01:02
row "control: a six-byte MAC address" ip "ok dst_mac $M" dst_mac $M
row "control: a six-byte address and mask" ip "ok dst_mac $M/24" dst_mac $M/ff:ff:ff:00:00:00
echo "--- MAC mask prefix length"
row "prefix /0 has no mask bits" ip "ok" dst_mac $M/0
row "prefix /49 is refused" ip "refused" dst_mac $M/49
row "prefix /64 is refused" ip "refused" dst_mac $M/64
row "prefix /65 is refused" ip "refused" dst_mac $M/65
row "control: prefix /1" ip "ok dst_mac $M/1" dst_mac $M/1
row "control: prefix /47" ip "ok dst_mac $M/47" dst_mac $M/47
row "control: prefix /48" ip "ok dst_mac $M" dst_mac $M/48
echo "--- erspan_opts without a mask"
row "erspan_opts with one field is refused" ip "refused" erspan_opts 1
row "erspan_opts with a 5000-byte first field is refused" ip "refused" erspan_opts "$(z 5000 | tr 0 1):1"
row "erspan_opts with a 4080-byte first field is refused" ip "refused" erspan_opts "$(z 4080 | tr 0 1):1:0:0"
row "control: erspan_opts with four fields" ip "ok erspan_opts 1:2:0:0/1:4294967295:0:0" erspan_opts 1:2:3:4
row "control: erspan_opts with a mask" ip "ok erspan_opts 1:2:0:0/1:255:0:0" erspan_opts 1:2:0:0/1:255:0:0
echo "--- gtp option fields"
row "gtp_opts with one field is refused" ip "refused" gtp_opts 1
row "gtp_opts with a one-field mask is accepted" ip "ok gtp_opts 01:02/ff:ff" gtp_opts 1:2/ff
row "gtp_opts with a third field is refused" ip "refused" gtp_opts 1:2:3
row "gtp_opts with empty fields is refused (control)" ip "refused" gtp_opts ::
row "control: gtp_opts with two fields" ip "ok gtp_opts 01:02/ff:ff" gtp_opts 1:2
row "control: gtp_opts with two fields and a mask" ip "ok gtp_opts 01:02/0f:0f" gtp_opts 1:2/f:f
done_rows
