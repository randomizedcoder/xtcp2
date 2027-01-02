#!/usr/bin/env bash
# The replay guest's checks (nix/kernel/nfs-replay.nix): that what the client
# reads through a mount the replay server answers is what the capture's
# server had. The files are the ones the capture guest seeded
# (nix/kernel/nfs-capture.nix), their content is made the same way here, and
# each read is one the capture workload made (nix/kernel/nfs-capture/
# workload.sh): the replay server answers a request from the capture's record
# of that request, so a read of a shape the capture never made has no record
# to be answered from. A check that fails names itself on the console as
# NFS_REPLAY_FAIL, which the guest's launcher fails the run on.
set -euo pipefail

mnt=$1
vers=$2

fail() {
  echo "NFS_REPLAY_FAIL $1"
  exit 1
}

# check DESCRIPTION GOT WANT
check() {
  if [ "$2" != "$3" ]; then
    fail "$1: got '$2', want '$3'"
  fi
  echo "replay check ok: $1"
}

# check_file DESCRIPTION PATH HASH-OF-ITS-CONTENT: a whole file, read as
# sha256sum reads it
check_file() {
  check "$1" "$(sha256sum "$2" | cut -d ' ' -f1)" "$3"
}

[ -d "$mnt/seed" ] || fail 'the mount has no seed directory'

check_file 'table.txt' "$mnt/seed/table.txt" "$(seq 1 150000 | sha256sum | cut -d ' ' -f1)"
check 'small.txt' "$(cat "$mnt/seed/small.txt")" 'small'
check_file 'hole.bin' "$mnt/seed/hole.bin" "$(dd if=/dev/zero bs=1M count=1 2>/dev/null | sha256sum | cut -d ' ' -f1)"
check 'link' "$(readlink "$mnt/seed/link")" 'small.txt'
check 'through the symlink' "$(cat "$mnt/seed/link")" 'small'
# The entries of a directory, sorted as the shell sorts them.
names() {
  local entries=() f
  for f in "$1"/*; do
    entries+=("${f##*/}")
  done
  echo "${entries[*]}"
}

# count DIRECTORY: its entries
count() {
  set -- "$1"/*
  echo "$#"
}

check 'many, the count' "$(count "$mnt/seed/many")" 40
many=$(names "$mnt/seed/many")
check 'many, the first and the last' "${many%% *} ${many##* }" 'entry1 entry9'
# The workload listed the mount's root, whose one entry before it made its
# own files there was the seeded directory.
case " $(names "$mnt") " in
  *" seed "*) echo 'replay check ok: a directory listing' ;;
  *) fail "a directory listing: got '$(names "$mnt")', want seed among the entries" ;;
esac

# /export is exported without crossmnt: a v3 lookup from /export into
# /export/seed/other is refused, an error reply; a v4.1 filehandle carries
# the filesystem id, and the client crosses into the other export by itself.
if [ "$vers" = 3 ]; then
  if cat "$mnt/seed/other/file.txt" > /dev/null 2>&1; then
    fail 'the other export: readable over v3, where the capture recorded a refusal'
  fi
  echo 'replay check ok: the other export is refused over v3'
else
  check 'the other export' "$(cat "$mnt/seed/other/file.txt")" 'the other export'
fi

# a 0600 file is denied to nobody (root reads it: the export has
# no_root_squash)
if (cd / && su nobody -s /bin/sh -c "cat $mnt/seed/denied"); then
  fail 'denied: readable by nobody, where the capture recorded a denial'
fi
echo 'replay check ok: denied'
