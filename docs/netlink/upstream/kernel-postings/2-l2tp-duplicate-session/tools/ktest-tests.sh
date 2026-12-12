export PATH=/nix/store/jv5kdlkwx0l8a7jdpg21g934ff30s319-which-2.25/bin:/nix/store/lfm00fnq66xfgbn099vqckabyl5jllz6-bash-interactive-5.3p20/bin:/nix/store/a50ml7za6h61m4mv4cdbvkl33c6sx5yn-coreutils-9.12/bin:/nix/store/8x4c8zah3fbnyckaic4sskjbw7d2y98n-util-linux-2.42.4-bin/bin:/nix/store/5sgjjiqn90zmvlvlgadw7ss00nn3hpjb-gnugrep-3.12/bin:/nix/store/x275j18p7dx6kv7vfj45saapbhbljia4-gnused-4.10/bin:/nix/store/aj08b694apkc1jay2akywym9ghlailf5-procps-4.0.7/bin:/nix/store/5zsc280i2i7bqgjn7kln87w1ss6li22f-findutils-4.11.0/bin:/nix/store/3i5qnvhsy1ncg0x4dgzw05il16r2r6ff-iputils-20250605/bin:/nix/store/vfxni1lg0jd11xihqfma32m8f7l8vf4y-dash-0.5.13.5/bin:/nix/store/6jw5614njszmn5v325j9lq1fwp4p6lyx-gawk-5.4.1/bin:/s/i-stock/ip:/bin
mkdir -p /var/run /run/netns /tmp /etc
ip link set lo up
# t TREE IPBIN TEST SHELL : run one iproute2 testsuite file the way testsuite/Makefile does
t() {
	cd /s/$1/testsuite; rm -f /tmp/errf
	IP=$2 STD_ERR=/tmp/e STD_OUT=/tmp/o ERRF=/tmp/errf unshare -n $4 tests/$3 > /tmp/out 2>&1; rc=$?
	if [ $rc = 127 ]; then v=SKIPPED; elif [ -e /tmp/errf ]; then v=FAILED; else v=PASS; fi
	echo "##### $3 ip=$2 sh=$4: $v ($(grep -c . /tmp/out) rows logged, $( [ -e /tmp/errf ] && grep -c expected /tmp/errf || echo 0) failed)"
	cat /tmp/out; [ -e /tmp/errf ] && cat /tmp/errf
	cd /
}
for sh in dash "busybox sh" "bash --posix"; do
t i-sr  /s/i-sr/ip/ip    ip/sr/hmac_secret.t "$sh"
t i-ila /s/i-ila/ip/ip   ip/ila/parse_error.t "$sh"
t i-ila /s/i-ila/ip/ip   ip/fou/parse_error.t "$sh"
done
t i-sr  /s/i-stock/ip/ip ip/sr/hmac_secret.t dash
t i-ila /s/i-stock/ip/ip ip/ila/parse_error.t dash
t i-ila /s/i-stock/ip/ip ip/fou/parse_error.t dash
cd /s/k-l2tp/tools/testing/selftests/net
echo "##### l2tp_session_id.sh"; bash ./l2tp_session_id.sh; echo "exit=$?"
echo "##### l2tp.sh"; bash ./l2tp.sh; echo "exit=$?"
ip netns list | wc -l
echo "##### dmesg"; dmesg | grep -i -E 'BUG|WARN|KASAN|lockdep|refcount|leak|Call Trace' | head -20; echo "dmesg lines: $(dmesg | wc -l)"
