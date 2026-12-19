#!/bin/sh
# nic-guest.sh TAG BZIMAGE INITRD: boot both cabled ports in a transient guest.
# INITRD must contain the guest init, example.sh and fwd.sh. The default pool
# on this host lives at /var/lib/libvirt/images (see k3a-nic.xml).
set -eu
[ "$#" -eq 3 ] || { echo "usage: $0 TAG BZIMAGE INITRD" >&2; exit 2; }
case "$1" in ''|*[!a-zA-Z0-9._-]*) echo "invalid log tag" >&2; exit 2 ;; esac
for image in "$2" "$3"; do
	[ -f "$image" ] && [ -r "$image" ] && [ -s "$image" ] || {
		echo "missing, empty or unreadable image: $image" >&2
		exit 2
	}
done

D=$(cd "$(dirname "$0")" && pwd)
log=$D/nic-guest-$1.log
tmp=$(mktemp -d /tmp/k3a-nic-XXXXXXXX)
guest=${tmp##*/}
volumes=
started=no
vm() { virsh -c qemu:///system "$@"; }
cleanup() {
	rc=$?
	if [ "$started" = yes ]; then
		# The transient guest normally disappears on poweroff.
		vm destroy "$guest" >/dev/null 2>&1 || true
	fi
	for volume in $volumes; do
		vm vol-delete --pool default "$volume" >/dev/null || rc=1
	done
	rm -f "$tmp/guest.xml" "$tmp/console"
	rmdir "$tmp"
	exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

upload() {
	size=$(stat -Lc %s -- "$2")
	vm vol-create-as default "$1" "$size" --format raw >/dev/null
	volumes="$volumes $1"
	vm vol-upload --pool default "$1" "$2"
}
sed "s/@GUEST@/$guest/g" "$D/k3a-nic.xml" > "$tmp/guest.xml"
upload "$guest-bz" "$2"
upload "$guest-initrd.gz" "$3"
vm create "$tmp/guest.xml"
started=yes
timeout 600 script -qec "virsh -c qemu:///system console $guest" /dev/null > "$tmp/console"
tr -d '\r' < "$tmp/console" | sed -n '/=== uname/,/=== end/p' > "$log"
if ! grep -q '^=== end' "$log" || ! grep -q '^--- rows passed:' "$log"; then
	echo "incomplete guest run: $log" >&2
	exit 1
fi
grep -q '^--- rows passed: 7, failed: 0' "$log"
