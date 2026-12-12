#!/bin/sh
# Run as: sudo sh /tmp/claude-1000/-home-das-Downloads-iproute2/73bcbc03-cdfc-41e9-8846-3155937c13d4/scratchpad/root-run.sh
# Real root, but every test runs in a fresh network namespace (unshare -n),
# so the host's interfaces and routes are not touched. Loads the ila module.
set -u
S=/tmp/claude-1000/-home-das-Downloads-iproute2/73bcbc03-cdfc-41e9-8846-3155937c13d4/scratchpad
OWNER=$(stat -c %u:%g $S)
export PATH=/nix/store/4298593522xgrr28874w20cvvs742r51-valgrind-3.27.1/bin:/nix/store/vs2sa1msvkjxbb70h47819zq8a9srj21-gnumake-4.4.1/bin:/nix/store/r5ri78axx1qggkjq3vawywlzglg70b5w-gcc-wrapper-16.2.0/bin:/nix/store/xahxrjs30p3mw0a42bqg9ikgkikskw8m-python3-3.14.8/bin:/nix/store/kwr0m60slsw7vr4r0v8fm3jlkc4v3xv9-util-linux-2.42.4/bin:$PATH
modprobe ila && echo "ila loaded"
for b in stock full; do
	cd $S/b-$b || exit 1
	unshare -n make -k -C testsuite alltests > $S/ts-lwt-$b-root.raw 2>&1
	chown -R $OWNER testsuite $S/ts-lwt-$b-root.raw
	echo "$b testsuite done"
done
cd $S
UNSHARE="unshare -n" python3 -I $S/lwt-table.py stock=$S/b-stock/ip/ip wave1=$S/b-wave1/ip/ip full=$S/b-full/ip/ip > $S/lwt-results-root.txt 2>&1
chown $OWNER $S/lwt-results-root.txt
ls /run/netns 2>/dev/null | sed 's/^/leftover netns: /'
echo done
