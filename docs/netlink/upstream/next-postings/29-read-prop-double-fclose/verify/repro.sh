#!/bin/sh
# The ASan verify, as run for asan-stock.txt / asan-fixed.txt /
# asan-fixed-success.txt (2026-12-14, gcc 16.2.0, glibc 2.44).
#
# Two builds of the same tree (iproute2 main a6af1156, plus the patch
# for the fixed one), made with a CC wrapper so every compile and link
# carries the sanitizer:
#
#	nix shell nixpkgs#bison nixpkgs#flex --command \
#		make CC="gcc -fsanitize=address" -j8
#
# (the build stops in netem's doc generation when LSan runs at exit —
# tc/tc is already linked by then; the runs below disable leak
# detection)
#
# The dummy's sysfs speed file is replaced through a private user+mount
# namespace, so no real sysfs file is touched and no root is used:

printf 'notanumber\n' > /tmp/jw/malformed_speed
printf '10000\n' > /tmp/jw/valid_speed

# stock, malformed:  ASan attempting double-free ... in read_prop
unshare -Urmn sh -c '
	mount -t sysfs none /sys
	ip link set lo up
	ip link add d0 type dummy
	ip link set d0 up
	mount --bind /tmp/jw/malformed_speed /sys/class/net/d0/speed
	ASAN_OPTIONS=detect_leaks=0 /tmp/jw/ipr-stock/tc/tc \
		qdisc add dev d0 root tbf rate 10% burst 16k latency 50ms
	echo "exit: $?"'

# patched, malformed: the two error lines, exit 1, no ASan report
unshare -Urmn sh -c '
	mount -t sysfs none /sys
	ip link set lo up
	ip link add d0 type dummy
	ip link set d0 up
	mount --bind /tmp/jw/malformed_speed /sys/class/net/d0/speed
	ASAN_OPTIONS=detect_leaks=0 <fixed tree>/tc/tc \
		qdisc add dev d0 root tbf rate 10% burst 16k latency 50ms
	echo "exit: $?"'

# patched, valid speed (10000): rate 10% computes, exit 0
unshare -Urmn sh -c '
	mount -t sysfs none /sys
	ip link set lo up
	ip link add d0 type dummy
	ip link set d0 up
	mount --bind /tmp/jw/valid_speed /sys/class/net/d0/speed
	ASAN_OPTIONS=detect_leaks=0 <fixed tree>/tc/tc \
		qdisc add dev d0 root tbf rate 10% burst 16k latency 50ms
	echo "exit: $?"
	tc qdisc show dev d0'
