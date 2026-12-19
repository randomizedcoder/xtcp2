# NFS subsystem analysis status

Last updated: 2026-12-18.

The design and plan live in [analysis-plan.md](analysis-plan.md). This file
records where each task stands, the evidence for what is done, and the
decisions made while executing the plan. Task IDs are the plan's `Nnn-Tmm`
and are never renumbered; a task is done when its "done when" passes as
run, with the evidence ID recorded here.

## Task ledger

| task | state | evidence | notes |
|---|---|---|---|
| N0-T01 plan document | **done** | this repo, [analysis-plan.md](analysis-plan.md) | written 2026-12-18 against the local tree (linux v7.4-rc4 `b6a9fa34ce41` — the same commit the flake's `linux-src` input pins) and reworked to the canonical borrIR layout on `main` before the PR (see the decision log) |
| N0-T02 attack-surface verification | **done** | [the verification log](#n0-t02-verification-log) below | one plan correction landed (nfsd netlink handler file); open question 3 resolved early, see [decision log](#decision-log) |
| N1-T01 compile DB extension | not started | | |
| N1-T02 roots + generated exclusion | not started | | |
| N1-T03 derivation rename + aliases | not started | | |
| N2-T01 rules enumeration | not started | | |
| N2-T02 fixtures + expected.json | not started | | |
| N2-T03 first full report | not started | | |
| N3-T01..T03 adjudication | not started | | |
| N4-T01 fuzz kernel | not started | | |
| N4-T02 crasher-collection loop | not started | | |
| N5-T01..T03 capture corpus | not started | | |
| N6-T01..T04 F2 harnesses | not started | | |
| N7-T01..T03 syzkaller | not started | | N7-T02 partially answered out of order by N0-T02 |
| N8-T01..T02 decoder harness | not started | | |
| N9-T01 first posting | not started | | |

## N0-T02 verification log

Every row of the plan's trust table, checked against v7.4-rc4
(`b6a9fa34ce41`) — the same commit the flake's `linux-src` input pins —
so every line number below is the pin's.

| surface | entry point(s), verified | result |
|---|---|---|
| Client RPC replies | `call_decode` (net/sunrpc/clnt.c:2674) → `rpc_decode_header` (:2772); per-op decoders `nfs2_xdr_dec_*` (fs/nfs/nfs2xdr.c:797), `nfs3_decode_dirent` (nfs3xdr.c:1964), `nfs4_xdr_dec_*` (nfs4xdr.c:6298, e.g. `nfs4_xdr_dec_layoutreturn` :7504), `decode_read_plus` (nfs42xdr.c:1081), `filelayout_decode_layout` (fs/nfs/filelayout/filelayout.c:643) | verified; plan's file list correct |
| Server RPC requests | `svcxdr_init_decode` (net/sunrpc/svc.c:1732, :1803) → `nfsd_dispatch` (fs/nfsd/nfssvc.c:1025) → `nfs3svc_decode_*` (fs/nfsd/nfs3xdr.c:535) / `nfsd4_proc_compound` (fs/nfsd/nfs4proc.c:3284) | verified |
| GSS token parsing | `svcauth_gss_accept` (net/sunrpc/auth_gss/svcauth_gss.c:1642), `gss_verify_mic` call sites (:734, :905), `gssx_dec_*` (net/sunrpc/auth_gss/gss_rpc_xdr.c:62) | verified |
| Mount option parsing | `nfs_init_fs_context` (fs/nfs/fs_context.c:1692), `nfs_fs_context_parse_param` (:588), `nfs_get_root` (fs/nfs/getroot.c:38); nfsd's control fs: `nfsd_init_fs_context` (fs/nfsd/nfsctl.c:1374) — added to the trust table | verified; `nfs_parse_mount_options` no longer exists — the fs_context conversion removed it, so the legacy `mount(2)` path arrives through `nfs_fs_context_parse_param` too (nothing to correct in the plan, recorded here because the legacy name still appears in older CVE writeups) |
| NFSv4 idmap / DNS | `nfs_idmap_request_key` (fs/nfs/nfs4idmap.c:279), `dns_query` call (fs/nfs/dns_resolve.c:28) | verified |
| rpc cache upcalls | `qword_get` (net/sunrpc/cache.c:1279), `cache_parse` callback dispatch (cache.c:922), genl `sunrpc_nl_ip_map_set_reqs_doit` (net/sunrpc/netlink.c:56) | verified |
| nfsd netlink admin | `nfsd_nl_threads_set_doit` (fs/nfsd/nfsctl.c:1703) and the other handlers — **in nfsctl.c, not nfssvc.c** | plan corrected (the plan's trust table cited "handlers in nfssvc.c") |
| sysctls and procfs | `nfs_cb_sysctls` (fs/nfs/sysctl.c:17), `write_threads` (fs/nfsd/nfsctl.c:424) and the `nfsdfs_files` table | verified |

Corrections applied to the plan by this pass:

- the nfsd netlink handlers' file (nfssvc.c → nfsctl.c);
- a tenth trust-table row for the nfsd control filesystem itself
  (`fsopen("nfsd")` → `nfsd_init_fs_context`), absent from the first
  draft;
- the fsopen description question (open question 3) resolved — see the
  decision log.

The plan's Kconfig assert list was also verified against v7.4-rc4, since
N1-T01 turns it into build assertions: `NFS_FS`, `NFS_V2`, `NFS_V3`,
`NFS_V3_ACL`, `NFS_V4`, `NFS_V4_2`, `PNFS_FILE_LAYOUT`,
`PNFS_FLEXFILE_LAYOUT`, `NFSD`, `NFSD_V2`, `NFSD_V4`, `NFSD_PNFS`,
`NFS_LOCALIO` (bool, fs/Kconfig:386), `LOCKD` (fs/Kconfig:358 — there is
no `fs/lockd/Kconfig`; the symbol lives in the top-level file, alongside
`LOCKD_V4`), `SUNRPC`, `SUNRPC_GSS` (net/sunrpc/Kconfig:6),
`RPCSEC_GSS_KRB5` (net/sunrpc/Kconfig:19). All present as named. N1-T01
should add `NFS_V4_0` (fs/nfs/Kconfig:100) to the list — it gates the
NFSv4.0-specific client code and the plan's first draft omitted it.

## Decision log

- **2026-12-18, out of band — the findings record scaffolded.** The
  netlink corpus
  ([docs/netlink/upstream](../netlink/upstream/README.md)) is the model
  for NFS findings writeups, so its conventions were absorbed and the
  mirror created ahead of the first finding:
  [docs/nfs/upstream/README.md](upstream/README.md) (index anatomy,
  finding-doc shape, C/S/P family IDs, posting discipline, the
  linux-nfs@ CC lists from MAINTAINERS, the "when a note is owed"
  rules) and a stub [email-log.md](upstream/email-log.md). It is empty
  by design — the first finding's row replaces the placeholder — and
  its "Location decision" section records the open choice between this
  directory and `kernel-nfs-*` rows in the netlink index (the plan and
  the scaffold both default to the separate record; the flip is cheap
  until the first finding is filed). A `summary.md` is deliberately not
  created: the netlink one exists because the corpus had tiers to
  prioritize; one is owed here when N3's first adjudicated findings
  exist.

- **2026-12-18, before the PR — the plan was reworked to `main`'s
  canonical borrIR layout.** The session's working checkout turned out to
  be 195 commits behind `origin/main` (branch `gobridge/fdb-write`, based
  at `f51b5caad`) and carried a staged, never-pushed borrIR restructure
  (`borrir.nix`/`compile-db-*.nix`/`roots.nix`) that `main` had since
  superseded with a different evolution
  (`nix/borrir/{iproute2,kernel}.nix`, adjudication rounds `0e8b93c58`,
  `abcec5d63`, `24913bda4`, `09fdb946c`, and
  [borrir-scope.md](../netlink/borrir-scope.md) — the kernel queue at 25
  review rows). The plan and this ledger were therefore re-referenced to
  `main`'s real state: the flake's `linux-src` pin (torvalds/linux
  v7.4-rc4 `b6a9fa34` — the same commit the local tree and every line
  number here are from) instead of a `kernel/…/source.json` that exists
  only in the stale checkout; `nix/borrir/kernel.nix`'s `rootDirs`/
  `rootFiles` instead of the staged `roots.nix`; `driver/rules/` and
  `driver/fixtures/` paths; the `borrir-nfs` target name (main's
  `borrir-kernel` family) instead of `borrir-kernel-nfs`; and the
  adjudicated-postfilter reality instead of the staged tree's
  unadjudicated run numbers. The staged restructure stays untouched in
  the user's tree; it is not part of this PR.
- **2026-12-18, N0-T02 — open question 3 resolved early.** syzkaller's
  `sys/linux/filesystem.txt` (master, checked 2026-12-18) answers it
  completely:
  - `fsopen(type ptr[in, string[filesystem]], ...)` — the fs name comes
    from the `filesystem` string group, and that group contains `"nfs"`,
    `"nfs4"` and `"nfsd"`. NFS option parsing is therefore reachable
    through the existing generic description, no syzkaller patch needed.
  - `fsconfig$FSCONFIG_SET_STRING(fd fd_fscontext, ..., key ptr[in,
    string], value ptr[in, string], ...)` — key and value are free
    strings, so arbitrary key/value pairs reach `nfs_fs_context_parse_param`.
  - `mount$nfs` / `mount$nfs4` legacy descriptions exist, with `opts
    ptr[in, fs_options[stringnoz]]`; syzkaller's own TODO (filesystem.txt
    lines 39-41) acknowledges the source shape and missing server
    setup, so these exercise option parsing and nothing after it.
  Consequence recorded for N7: the option-parsing surface needs no
  description work; the *mounted-NFS* surface does (or an in-guest server
  that mounts survive), which stays N7-T02's real question. The plan's
  open question 3 and F1 section are updated to say this.
- **2026-12-18, N0-T01 — plan recorded the deferred decisions as open
  questions** (1-5 in the plan). Open question 3 is since resolved; the
  others remain open as written.

## Next action

N1-T01: create `nix/borrir/nfs.nix` following `nix/borrir/kernel.nix`
(`rootDirs` = the five trees, the Kconfig assert pass, the
`_gen.c` generated-source exclusion), register it in
`nix/borrir/default.nix`, then `nix build path:.#borrir-nfs-compile-db -L`
and record the entry count and build time. Nothing in N1 depends on a
decision from the open questions, so N1 can start while questions 1, 2,
4 and 5 are open.
