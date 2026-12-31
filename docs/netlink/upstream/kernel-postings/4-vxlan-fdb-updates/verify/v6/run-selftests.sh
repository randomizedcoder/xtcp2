# run-k3a5.sh: the VXLAN and FDB selftests, complete output
export PATH=/nix/store/x9l28hzxsfhq1mql2qa40k68c50ammav-net-tools-2.10/bin:/nix/store/x9l28hzxsfhq1mql2qa40k68c50ammav-net-tools-2.10/sbin:/nix/store/3i5qnvhsy1ncg0x4dgzw05il16r2r6ff-iputils-20250605/bin:/nix/store/gp92bhb3jlc4b94j8fnsphwvd4362l99-netsniff-ng-0.6.9/bin:/nix/store/gp92bhb3jlc4b94j8fnsphwvd4362l99-netsniff-ng-0.6.9/sbin:/nix/store/aj08b694apkc1jay2akywym9ghlailf5-procps-4.0.7/bin:/nix/store/aj08b694apkc1jay2akywym9ghlailf5-procps-4.0.7/sbin:/nix/store/jxdnij4jwgrf4hm8lys7ljaj86vx20b1-socat-1.8.1.3/bin:/nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/bin:/nix/store/pi780wawqhdq6ynm5jxw92q087igq8c2-ethtool-7.2/sbin:/nix/store/5sgjjiqn90zmvlvlgadw7ss00nn3hpjb-gnugrep-3.12/bin:/nix/store/x275j18p7dx6kv7vfj45saapbhbljia4-gnused-4.10/bin:/nix/store/6jw5614njszmn5v325j9lq1fwp4p6lyx-gawk-5.4.1/bin:/nix/store/8x4c8zah3fbnyckaic4sskjbw7d2y98n-util-linux-2.42.4-bin/bin:/nix/store/8x4c8zah3fbnyckaic4sskjbw7d2y98n-util-linux-2.42.4-bin/sbin:/nix/store/2349jkizd417cgx1w4bb22cplqr4yzbk-tcpdump-4.99.7/bin:/nix/store/dknrm8yzqy9dgs9wlbr16gn5pmbl9gc1-iptables-1.8.13/bin:/nix/store/dknrm8yzqy9dgs9wlbr16gn5pmbl9gc1-iptables-1.8.13/sbin:/nix/store/jv5kdlkwx0l8a7jdpg21g934ff30s319-which-2.25/bin:/nix/store/5zsc280i2i7bqgjn7kln87w1ss6li22f-findutils-4.11.0/bin:/nix/store/bya4ansy58az5133kryqp2cvrxbnz8qy-python3-3.14.10/bin:/nix/store/l61b7akyg90i6fnw96spap7s44cv4k12-kmod-31/bin:/nix/store/l61b7akyg90i6fnw96spap7s44cv4k12-kmod-31/sbin:/nix/store/jcfp7ykkgcc3k0dda8j0km7ma0viaizh-diffutils-3.12/bin:$PATH
cd /scratch/k3a8/tools/testing/selftests/net
for t in $(cat /proc/cmdline | sed 's/.*tests=\([^ ]*\).*/\1/' | tr , ' '); do
	echo "=== $t"
	case $t in
	fib_nexthops.sh) bash ./$t -t "ipv4_fdb_grp_fcnal ipv6_fdb_grp_fcnal" 2>&1 ;;
	forwarding/*) (cd forwarding && bash ./${t#forwarding/} 2>&1) ;;
	*) bash ./$t 2>&1 ;;
	esac
	echo "=== rc $t: $?"
done
