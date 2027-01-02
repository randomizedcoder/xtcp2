# NFS wire captures

Traffic of the Linux NFS client on the wire, captured between the client
and the kernel's own `nfsd`, for the replay server (`tools/nfsreplay`)
and as seeds for reply-side fuzzing (`docs/nfs/analysis-plan.md`, N5
and N6).

The capture guest is `nix/kernel/nfs-capture.nix`: one guest running
`nfsd` and the client on its own loopback on a stock kernel from the
pin, with tcpdump on `lo`, running the checked workload of
`nix/kernel/nfs-capture/workload.sh`. The client is therefore the real
kernel client, with its readahead, its attribute cache and its
retransmission timers; the bytes are what the pinned kernel sends.

## Layout

One directory per kernel version (`7_4_0_rc4`), holding:

| Path | What it is |
| --- | --- |
| `manifest.json` | The kernel version, the kernel source commit, the marker port, and each capture: its file, SHA-256, size, frame count, mount options, the counts of calls and replies, the procedures seen per program, and the phases |
| `captures/*.pcap` | The captures themselves, taken on `lo` from before the mount to after the unmount |
| `index/*.jsonl` | One line per RPC message: its direction, its place in the byte stream (so a replay serves the captured bytes), its frame, its transaction id, the program, version and procedure or the reply's state, and the workload phase it fell in |
| `mounts/*.txt` | `nfsstat -m` of each capture's mount |

The replay server (`tools/nfsreplay`) reads the pcaps; the manifest is
the corpus's table of contents and the index is for people and for
other tools. `nix run .#nfsreplay -- index -dir
pkg/nfswire/testdata/7_4_0_rc4 -check` fails if the manifest or an
index is stale against the pcaps.

## The captures of 7.4.0-rc4

| Name | Mount | What it holds |
| --- | --- | --- |
| `nfsv3` | `vers=3,sec=sys` | The whole workload under NFSv3 |
| `nfsv3-readdir` | `vers=3,sec=sys,nordirplus` | The directory steps, with READDIR where the default mount sends READDIRPLUS |
| `nfsv41` | `vers=4.1,sec=sys` | The whole workload under NFSv4.1 |
| `nfsv41-sys` | `vers=4.1,sec=sys` | The whole workload with `sec=sys` specified explicitly, used by the replay guest |
| `nfsv41-krb5i` | `vers=4.1,sec=krb5i` | The whole workload under RPCSEC_GSS integrity |
| `nfsv41-krb5` | `vers=4.1,sec=krb5` | The directory steps under RPCSEC_GSS authentication only |
| `nfsv41-krb5p` | `vers=4.1,sec=krb5p` | The directory steps under RPCSEC_GSS privacy |

Each capture is of a fresh mount: the session set-up (EXCHANGE_ID,
CREATE_SESSION) is in every NFSv4.1 capture. The AUTH_SYS NFSv4.1
captures open the session under `krb5i`, ask `SECINFO_NO_NAME` and
continue under AUTH_SYS; that is the pinned kernel's behaviour for a
mount with no `sec` option when the server offers GSS, and the GSS
calls are in those captures too.

## Phases and the marker port

The workload marks each of its steps on the wire: every step first
sends one UDP datagram to the marker port (65530, in the manifest) on
the loopback, and the capture records them alongside the NFS traffic.
The index of a message names the step it fell in (`phase`), and the
manifest lists the phases in order; a replay can therefore serve a
step's records in the capture's order. Besides NFS and the markers, a
capture carries the RPC programs around the mount, each named in the
manifest with the procedures seen: NFSv3 has portmap, mountd, statd
and the lock manager (NLM); NFSv4.1 has the callback channel from the
server to the client (program 1073741824).

## Replay and snapshots

The server first looks for a recorded call with matching arguments.
When a client's NFSv3 READ or NFSv4.1 read-only compound asks for a
different range, the server assembles that range from the file's
captured READ replies. A gap in the capture produces a miss. Only a
recorded end-of-file indication permits a short final read.

With `serve -snapshot NAME`, the server uses only exchanges completed
by the end of the named phase. This limit also applies to file content
and directory delegation grants. A snapshot cannot answer an unknown
file handle using another file's record. Use `NAME#n` to select a
particular occurrence of a repeated phase.

## Regenerating the corpus

1. `nix run .#test-nfs-capture-vm -- --accel=kvm` takes the captures; the
   evidence directory it prints holds them under `captures/`, one
   `*.pcap` and one `*-mount.txt` per capture.
2. Copy the pcaps into `captures/` and the `nfsstat -m` outputs into
   `mounts/`, named as the manifest names them.
3. Rebuild the manifest and the indexes, and check them:

   ```console
   $ nix run .#nfsreplay -- index -dir pkg/nfswire/testdata/7_4_0_rc4 \
       -kernel 7.4.0-rc4 -source-commit b6a9fa34ce4187cb69d3c588a4bbffc31ce5db8f
   $ nix run .#nfsreplay -- index -dir pkg/nfswire/testdata/7_4_0_rc4 -check
   ```

For an existing corpus, `index -dir DIR` reuses the kernel version and
source commit in its manifest. Supply both flags for a new corpus.

A new kernel version gets a new directory. The capture guest's kernel is
the same pin as everything else in the repository, so the directory name
and the manifest's `source_commit` follow it.

A capture holds nothing to reuse as a credential: the KDC's keytab is
made in the guest for each run and is not on the wire, and any ticket a
call carried has expired. The replay guest, `nix run .#test-nfs-replay-vm
-- --accel=kvm`, mounts the two AUTH_SYS captures of the whole workload,
`nfsv3` and `nfsv41-sys`, from the replay server, which answers the
client's calls from the capture's records.
