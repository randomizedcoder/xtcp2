#!/bin/sh
# demo-next.sh TREE: the rows for the iproute2-next cleanup (the length checks
# of the enc option parsers). An option of 4096 bytes is refused; one of 4095
# bytes goes as far as it did before.
TREE="${1:?usage: demo-next.sh <iproute2 tree>}"
[ -n "${IN_NS:-}" ] || exec env IN_NS=1 unshare -Urmn "$0" "$@"
export TC="$TREE/tc/tc" IP="$TREE/ip/ip" ASAN_OPTIONS=detect_leaks=0
. "$(dirname "$(readlink -f "$0")")/lib.sh"
echo "--- vxlan_opts"
row "key of 4096 bytes is refused" ip "refused" vxlan_opts "$(z 4096)"
row "key of 4096 bytes with a mask is refused" ip "refused" vxlan_opts "$(z 4096)/1"
row "mask of 4096 bytes is refused" ip "refused" vxlan_opts "1/$(z 4096)"
row "control: key of 4095 bytes" ip "ok vxlan_opts 0/4784127" vxlan_opts "$(z 4095)"
row "control: mask of 4095 bytes" ip "ok vxlan_opts 1/0" vxlan_opts "1/$(z 4095)"
echo "--- erspan_opts"
row "key of 4096 bytes is refused" ip "refused" erspan_opts "1:$(z 4089)2:0:0/1:255:0:0"
row "mask of 4096 bytes is refused" ip "refused" erspan_opts "1:2:0:0/1:$(z 4087)377:0:0"
row "control: mask of 4095 bytes" ip "ok erspan_opts 1:2:0:0/1:255:0:0" erspan_opts "1:2:0:0/1:$(z 4086)377:0:0"
row "control: key of 4095 bytes" ip "ok erspan_opts 1:2:0:0/1:255:0:0" erspan_opts "1:$(z 4088)2:0:0/1:255:0:0"
echo "--- gtp_opts"
row "key of 4096 bytes is refused" ip "refused" gtp_opts "$(z 4094):1/f:f"
row "mask of 4096 bytes is refused" ip "refused" gtp_opts "1:2/$(z 4094):f"
row "control: key of 4095 bytes" ip "ok gtp_opts 00:01/0f:0f" gtp_opts "$(z 4093):1/f:f"
row "control: mask of 4095 bytes" ip "ok gtp_opts 01:02/00:0f" gtp_opts "1:2/$(z 4093):f"
echo "--- pfcp_opts"
row "key of 4096 bytes is refused" ip "refused" pfcp_opts "$(z 4094):1/ff:1"
row "mask of 4096 bytes is refused" ip "refused" pfcp_opts "1:1/$(z 4094):1"
row "control: key of 4095 bytes" ip "ok pfcp_opts 00:1/ff:1" pfcp_opts "$(z 4093):1/ff:1"
row "control: mask of 4095 bytes" ip "ok pfcp_opts 01:1/00:1" pfcp_opts "1:1/$(z 4093):1"
echo "--- geneve_opts"
row "key of 4096 bytes is refused" ip "refused" geneve_opts "0102:80:$(z 4088)"
row "key of 4096 bytes with a mask is refused" ip "refused" geneve_opts "0102:80:$(z 4088)/ffff:ff:ff"
row "mask of 4096 bytes is refused" ip "refused" geneve_opts "0102:80:00/ffff:ff:$(z 4088)"
row "500 short options without a mask are refused" ip "refused" geneve_opts "$(i=0; while [ $i -lt 499 ]; do printf "1:1:1,"; i=$((i+1)); done)1:1:1"
row "control: key of 4095 bytes (the kernel refuses it)" ip "refused" geneve_opts "0102:80:$(z 4087)"
row "control: one option" ip "ok geneve_opts 0102:80:00010202/ffff:ff:ffffffff" geneve_opts 0102:80:00010202
row "control: two options with masks" ip "ok geneve_opts 0102:80:00010202/ffff:ff:ffffffff,0103:01:0a0b0c0d/ffff:ff:ffffffff" geneve_opts 0102:80:00010202/ffff:ff:ffffffff,0103:01:0a0b0c0d/ffff:ff:ffffffff
done_rows
