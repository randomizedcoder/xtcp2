B=/bin/busybox
export PATH=/nix/store/bya4ansy58az5133kryqp2cvrxbnz8qy-python3-3.14.10/bin:/nix/store/lfm00fnq66xfgbn099vqckabyl5jllz6-bash-interactive-5.3p20/bin:/nix/store/5sgjjiqn90zmvlvlgadw7ss00nn3hpjb-gnugrep-3.12/bin:/nix/store/a50ml7za6h61m4mv4cdbvkl33c6sx5yn-coreutils-9.12/bin:/bin
$B --install -s /bin 2>/dev/null
IP=/s/stock-plain/ip/ip; TC=/s/stock-plain/tc/tc
echo "=== uname: $($B uname -r)"
$B mkdir -p /run /var /tmp /etc /sys/kernel/debug; $B ln -s /run /var/run
$B ln -sf /nix/store/lfm00fnq66xfgbn099vqckabyl5jllz6-bash-interactive-5.3p20/bin/bash /bin/bash; $B mkdir -p /etc/iproute2 /usr/bin /usr/sbin /sbin; $B cp /s/stock-plain/etc/iproute2/ematch_map /etc/iproute2/; $B ln -sf /bin/busybox /usr/bin/env
$B mount -t tmpfs tmpfs /tmp; $B mount -t tmpfs tmpfs /run; $B mount -t debugfs d /sys/kernel/debug
$B cp -r /s/tdc /tmp/tdc; cd /tmp/tdc
echo "--- tdc: the two new tests"
python3 ./tdc.py -e e3c7 b9d4 2>&1 | $B tail -12
echo "--- tdc: all of matchall.json"
python3 ./tdc.py -f tc-tests/filters/matchall.json 2>&1 | $B grep -E '^(not ok|# |ok .*(e3c7)|1\.\.)|Traceback|rror' | $B grep -v 'Unable to find' | $B head -40
python3 ./tdc.py -f tc-tests/filters/matchall.json 2>&1 | $B grep -c '^ok '
echo "--- tdc: all of cgroup.json"
python3 ./tdc.py -f tc-tests/filters/cgroup.json 2>&1 | $B grep -E '^(not ok|# |ok .*(b9d4)|1\.\.)|Traceback|rror' | $B grep -v 'Unable to find' | $B head -40
python3 ./tdc.py -f tc-tests/filters/cgroup.json 2>&1 | $B grep -c '^ok '
cd /
echo "--- extra: dummy, skip_hw / skip_sw / replace"
$IP link add d0 type dummy; $IP link set d0 up; $TC qdisc add dev d0 ingress
$TC -echo filter add dev d0 ingress pref 5 protocol ip matchall skip_hw action ok; echo "rc=$?"
$TC -echo filter add dev d0 ingress pref 6 protocol ip matchall skip_sw action ok; echo "skip_sw rc=$?"
$TC -echo filter add dev d0 ingress handle 7 pref 1 cgroup action ok; echo "rc=$?"
$TC -echo filter replace dev d0 ingress handle 7 pref 1 cgroup action drop; echo "replace rc=$?"
$TC filter show dev d0 ingress
echo "--- extra: netdevsim with hw-tc-offload on"
echo "1 1" > /sys/bus/netdevsim/new_device
N=$($B ls /sys/bus/netdevsim/devices/netdevsim1/net/ | $B head -1); echo "dev=$N"
$IP link set $N up; /nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/bin/ethtool -K $N hw-tc-offload on; /nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/bin/ethtool -k $N | $B grep hw-tc
$TC qdisc add dev $N ingress
$TC -echo filter add dev $N ingress pref 5 protocol ip matchall action ok; echo "rc=$?"
$TC -echo filter add dev $N ingress pref 6 protocol ip matchall skip_sw action ok; echo "skip_sw rc=$?"
$TC filter show dev $N ingress
$B dmesg | $B grep -i -E 'BUG|KASAN|WARNING|Oops|refcount' | $B head
echo "=== end"
