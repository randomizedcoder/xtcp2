#!/bin/sh
# The NFS capture's workload: a deterministic walk through the operations a
# client and a server exchange in ordinary use, run once per mount. Every
# step is one or a few NFS procedures; steps whose failures are part of the
# protocol's surface (ENOENT, EACCES, a non-empty directory) are expected to
# fail and are checked for it.
#
# usage: workload.sh MOUNTPOINT EXPORTDIR VERSION [PROFILE]
# MOUNTPOINT is the client's mount and EXPORTDIR the same tree on the server
# (the two share the guest): files seeded there are not in the client's cache,
# and opening one there recalls a delegation the client holds. VERSION is 3
# or 4.1, for the steps whose outcome differs between the two. PROFILE is
# full (the default, every step), dirs (only the directory-reading steps, for
# a mount whose nordirplus option makes the client send READDIR where its
# default is READDIRPLUS) or gss (every step, for a krb5 mount, where a user
# without a ticket of their own cannot use the mount at all, not even for a
# world-readable file: one step's outcome differs).
#
# Every step first sends one UDP datagram to the capture's marker port,
# naming the step, so the capture itself says which step the requests around
# it belong to. Prints NFS_WORKLOAD_DONE and exits 0, or prints
# NFS_WORKLOAD_FAIL for each unexpected outcome and exits 1.
m=$1
server=$2
vers=$3
profile=${4:-full}
fails=0

finish() {
	if [ "$fails" -ne 0 ]; then
		printf 'NFS_WORKLOAD_FAIL: %s step(s)\n' "$fails"
		exit 1
	fi
	echo NFS_WORKLOAD_DONE
	exit 0
}

# mark TEXT  one datagram to the marker port (65530, above the kernel's
# ephemeral port range); nothing listens there, and the capture takes it on
# lo
mark() {
	printf '%s' "$1" > /dev/udp/127.0.0.1/65530
}

step_ok() {
	printf 'ok   %s\n' "$1"
}

step_bad() {
	printf 'NFS_WORKLOAD_FAIL step=%s: %s\n' "$1" "$2"
	fails=$((fails + 1))
}

# expect_ok NAME COMMAND...  a failure prints the command's last lines
expect_ok() {
	name=$1
	shift
	mark "step: $name"
	if out=$("$@" 2>&1); then
		step_ok "$name"
	else
		step_bad "$name" "exit $?"
		printf '%s\n' "$out" | tail -n 8
	fi
}

# expect_world_readable NAME COMMAND...  nobody reads a world-readable file:
# allowed under AUTH_SYS, and refused under RPCSEC_GSS, where rpc.gssd
# starts a context with the caller's own credentials or the machine's for
# root, and has none for a user with no ticket
expect_world_readable() {
	if [ "$profile" = gss ]; then
		expect_fail "$@"
	else
		expect_ok "$@"
	fi
}

# expect_fail NAME COMMAND...  the command must fail
expect_fail() {
	name=$1
	shift
	mark "step: $name"
	if "$@" >/dev/null 2>&1; then
		step_bad "$name" "succeeded where the protocol says it must fail"
	else
		step_ok "$name"
	fi
}

cd "$m" || exit 1

# the owner a chown names. AUTH_SYS carries the number itself; RPCSEC_GSS
# carries a name, which has to resolve on the client, so the user must exist
if [ "$profile" = gss ]; then
	owner=nobody:nogroup
else
	owner=1234:5678
fi

case "$profile" in
full | gss) ;;
dirs)
	mark 'step: readdir, many entries'
	mkdir dir || exit 1
	touch dir/a dir/b dir/.hidden || exit 1
	expect_ok 'readdir, many entries' ls -l seed/many
	expect_ok 'readdir' ls -l .
	expect_ok 'readdir, hidden' ls -la dir
	# leave the tree as it was found: the full walk runs on the same export
	# and starts by creating dir itself
	expect_ok 'remove' rm dir/a dir/b dir/.hidden
	expect_ok 'rmdir' rmdir dir
	finish
	;;
*)
	printf 'NFS_WORKLOAD_FAIL: unknown profile %s\n' "$profile"
	exit 1
	;;
esac

# READ, READLINK and LOOKUP of files the server seeded before the mount, so
# none of them is a cache hit: a file larger than one read, a small one, a
# sparse one, a symlink, a directory of many entries, one directory crossing
# into the second export, and a file nobody may not open.
expect_ok 'read, larger than one reply' sha256sum seed/table.txt
expect_ok 'read' cat seed/small.txt
expect_ok 'read at an odd offset' dd if=seed/table.txt of=/dev/null bs=1024 skip=701 count=7
expect_ok 'read a sparse file' sha256sum seed/hole.bin
expect_ok 'readlink' readlink seed/link
expect_ok 'read through a symlink' cat seed/link
expect_ok 'readdir plus, many entries' ls -l seed/many
# /export is exported without crossmnt (rpc.mountd 3.1.1 cannot serve a mount
# of an export that has it). A v3 lookup from /export into /export/seed/other
# is refused, an error reply; a v4.1 filehandle carries the filesystem id, and
# the client crosses into the other export of the same server by itself.
case "$vers" in
	3) expect_fail 'lookup across an export boundary' cat seed/other/file.txt ;;
	*) expect_ok 'read across an export boundary' cat seed/other/file.txt ;;
esac
expect_fail 'open, EACCES' su nobody -s /bin/sh -c 'cat seed/denied'

# WRITE (the server exports async on ext4, so each reply is UNSTABLE and the
# client follows with COMMIT), READ, READDIRPLUS / READDIR.
mark 'step: readdir plus'
printf 'hello from the capture workload\n' > hello.txt || exit 1
seq 1 9000 > table.txt || exit 1
mkdir dir || exit 1
touch dir/a dir/b dir/c || exit 1
expect_ok 'readdir plus' ls -l .
expect_ok 'readdir plus, hidden' ls -la dir
expect_ok 'read' cat hello.txt
expect_ok 'read at an odd offset' dd if=table.txt of=/dev/null bs=1024 skip=7 count=3

# SYMLINK / CREATE of a link, READLINK, LOOKUP through it, LINK.
expect_ok 'symlink' ln -s hello.txt link
expect_ok 'readlink' readlink link
expect_ok 'read through a symlink' cat link
expect_ok 'link' ln table.txt hard

# RENAME, SETATTR of mode, owner, times and size, O_TRUNC.
expect_ok 'rename' mv hello.txt moved.txt
expect_ok 'chmod' chmod 640 moved.txt
expect_ok 'chown' chown "$owner" moved.txt
expect_ok 'utimes' touch -d @1577836800 moved.txt
expect_ok 'truncate' truncate -s 100 moved.txt
expect_ok 'open O_TRUNC' sh -c ': > table.txt'

# UNSTABLE WRITE and COMMIT. A flush from close() or fsync() is a stable
# one (the client asks for FILE_SYNC and there is nothing to commit); only
# the background flusher writes UNSTABLE. So: shorten the flusher's timers,
# write without an fsync (busybox's dd fsyncs at exit), keep the file open
# until the flusher has written the pages, then fsync the file, which is a
# COMMIT of what the flusher wrote.
mark 'step: write, held open for the flusher'
echo 50 > /proc/sys/vm/dirty_writeback_centisecs
echo 50 > /proc/sys/vm/dirty_expire_centisecs
# the unstable-write step: a descriptor kept open until the flusher has
# written the pages, then an fsync of the file. If the pages were still
# dirty at the fsync, it would write them stably and there would be
# nothing to commit. The wait is bounded, so a flusher that never writes
# fails the step instead of hanging it.
expect_ok 'write, held open for the flusher' timeout 15 sh -c "
	exec 3> big.bin
	head -c 300000 /dev/zero >&3
	echo flusher >&3
	until grep -q '^Dirty: *0 kB' /proc/meminfo; do sleep 0.25; done
	fsync big.bin
"
expect_ok 'write zeros, stable' dd if=/dev/zero of=zero.bin bs=4096 count=32
expect_ok 'sync' sync

# READ of a file this client wrote: drop the caches first, or the page cache
# answers and nothing reaches the server
mark 'step: read after a cache drop'
echo 3 > /proc/sys/vm/drop_caches
expect_ok 'read after a cache drop' sha256sum table.txt
expect_ok 'write, read again after a cache drop' sh -c 'echo again >> moved.txt; echo 3 > /proc/sys/vm/drop_caches; cat moved.txt > /dev/null'

# STATFS / FSSTAT and FSINFO, and LOOKUPs that must fail.
expect_ok 'statfs' df -k .
expect_fail 'lookup, ENOENT' test -e nope
expect_fail 'read, ENOENT' cat nope
expect_fail 'rmdir of a non-empty directory' rmdir dir

# REMOVE of files and a directory, MKNOD / CREATE of a FIFO.
expect_ok 'remove' rm dir/a dir/b dir/c
expect_ok 'rmdir' rmdir dir
expect_ok 'fifo' mkfifo fifo
expect_ok 'remove the rest' rm fifo hard link moved.txt table.txt

# ACCESS, which only a caller without capabilities triggers: the server is
# exported no_root_squash, so the 0600 file stays root's and nobody is denied.
mark 'step: access, allowed'
printf 'world readable\n' > world.txt || exit 1
printf 'root only\n' > secret.txt || exit 1
chmod 0644 world.txt || exit 1
chmod 0600 secret.txt || exit 1
expect_world_readable 'access, allowed' su nobody -s /bin/sh -c 'cat world.txt'
expect_fail 'access, denied' su nobody -s /bin/sh -c 'cat secret.txt'
expect_ok 'remove' rm world.txt secret.txt

# Record locks. On NFSv4.1 the server delegates an open file to its only
# client, which then locks locally: the server-side open in the pipeline
# recalls the delegation (a callback, a DELEGRETURN), and the locks that follow
# go to the server. The blocking one comes last.
mark 'step: record lock, after a delegation recall'
printf 'lock\n' > lockfile || exit 1
expect_ok 'record lock, after a delegation recall' \
	sh -c "( : >> '$server/lockfile'; echo go ) | nfs-lock '$m/lockfile' recalled"
# the server keeps the file open for writing, so no delegation comes back
expect_ok 'record lock, blocking' \
	sh -c "exec 9>>'$server/lockfile'; exec nfs-lock '$m/lockfile' wait"
expect_ok 'remove' rm lockfile

finish
