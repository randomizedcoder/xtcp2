#!/usr/bin/env bash
# The client-side fuzz workload (nix/kernel/nfs-client-fuzz.nix): a
# reader's walk of a mounted tree, each read one the capture workload made
# (nix/kernel/nfs-capture/workload.sh) in the shape it made it, so the
# replay server has a record to answer it from -- and the mutator a reply
# to change on its way back. The workload fails nothing itself: an
# operation's failure is the client's answer to a changed reply, counted,
# not the run's end. It prints one line per operation, each failure with
# the operation's own last words, and a last line with the counts, which
# the guest's init puts on the console:
#
#   NFS_FUZZ_WORKLOAD ok=N err=N
#
# The lookup of the arm token is not a read: it is the request that arms
# the mutator (nfsreplay serve -mutate-arm), expected to find nothing.
#
# usage: fuzz-workload MOUNTPOINT ARM-TOKEN
set -euo pipefail

mnt=$1
arm=$2

fail() {
  echo "NFS_FUZZ_WORKLOAD_FAIL $1"
  exit 1
}

ok=0
err=0

# op NAME COMMAND...: run a command, count it by its outcome, and keep a
# failure's last line of complaint
op() {
  local name=$1
  shift
  local rc=0 why
  "$@" >/dev/null 2>/tmp/op.err || rc=$?
  if [ "$rc" -eq 0 ]; then
    ok=$((ok + 1))
    echo "ok $name"
  else
    err=$((err + 1))
    why=$(tail -n 1 /tmp/op.err)
    echo "err $name rc=$rc: $why"
  fi
}

[ -d "$mnt/seed" ] || fail 'the mount has no seed directory'

# The first request that names the arm token arms the mutator: the mount
# is made unopposed, and every reply after this lookup is the mutator's.
# It finds nothing, as the capture has no such file.
if [ -e "$mnt/$arm" ]; then
  fail 'the arm token names a file'
fi
echo "armed: lookup $arm"

# The reads of the capture's first phase, each in the shape it made it and
# in its order: the directory listings (the forty-entry directory, the
# export's root, the directory with hidden entries), whole small files,
# reads at odd offsets, the two large files hashed whole and the symlink;
# and one of them again, from the cache. Nothing else. The capture's later
# phases wrote files at the root and removed them again: their records are
# of a state that no longer holds, and a read the capture never made has
# no record. Either is refused in the control as much as in a mutated
# case.
op 'ls -l many' ls -l "$mnt/seed/many"
op 'ls -l root' ls -l "$mnt"
op 'ls -la dir' ls -la "$mnt/dir"
op 'sha256 table.txt' sha256sum "$mnt/seed/table.txt"
op 'cat small.txt' cat "$mnt/seed/small.txt"
op 'read at odd offset, 701' dd if="$mnt/seed/table.txt" of=/dev/null bs=1024 skip=701 count=7
op 'sha256 hole.bin' sha256sum "$mnt/seed/hole.bin"
op 'readlink link' readlink "$mnt/seed/link"
op 'cat link' cat "$mnt/seed/link"
op 'cat small.txt, again' cat "$mnt/seed/small.txt"

echo "NFS_FUZZ_WORKLOAD ok=$ok err=$err"
