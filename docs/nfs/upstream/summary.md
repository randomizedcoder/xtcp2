# Upstream NFS bug summary

Consolidated 2026-12-22 — the first summary this corpus owes (the
scaffold's decision: one is owed when N3's first adjudicated findings
exist, and C1 was adjudicated 2026-12-19). Upstream-state claims use
the pin (torvalds v7.4-rc4 `b6a9fa34ce41`) and each report's recorded
HEAD checks; the lore duplicate search for C1 is outstanding (lore's bot
check refuses scripted queries — a browser task before sending, recorded
in [posting 1](kernel-postings/1-try-migration-fattr-leak/)).

**Inventory (2026-12-22):** one real finding — [C1](kernel-try-migration-fattr-leak/), drafted as
[kernel posting 1](kernel-postings/1-try-migration-fattr-leak/) and
unsent; ten by-design rows (closed, the corpus's tolerance evidence);
one non-NFS side lead from the fuzz-kernel work. The first scan's queue
settled at 2,468 findings, 11 review rows, 2,457 proven false
positives. Everything unsent stays unsent until the user says so.

## The finding

| finding | state | next step |
|---|---|---|
| [C1 — nfs4_try_migration kfree()s uninitialized memory and leaks the fattr on allocation failure](kernel-try-migration-fattr-leak/) ([posting 1](kernel-postings/1-try-migration-fattr-leak/), `[PATCH 0/1]`) | drafted and machine-verified 2026-12-19, unsent; no review copy mailed | the user decides (the two-open-postings rule counts across both corpora); before sending, the lore search in a browser, then `send.sh` by hand without `--dry-run` |

C1 is the corpus's first real finding: the one row of 73 that survived
the N3 adjudication, found by a borrIR E0007 leak that led the read to
a wild `kfree()` borrIR itself cannot model (the freed value is an
uninitialized load, so no E0002/E0008 fires for it). The fix is one
line (`kfree(locations->fattr)` → `kfree(fattr)` at the `out:` label);
the posting carries two `Fixes:` tags (2022 and 2024) and
`Cc: stable@vger.kernel.org`, and claims no runtime reproduction — the
fuzz kernel below is the vehicle for that, when one is wanted.

## Closed, not actionable (the by-design residue)

The ten rows the N3 adjudication kept after proving 62 false
positives — each re-read against the tree before accepting. They are
the corpus's documented tolerance: kernel idioms the ownership model
cannot see. The proofs are in
[the N3 log](../analysis-status.md#n3-log-adjudication).

| rows | why they stay |
|---|---|
| clntproc.c:123, svclock.c:369, inode.c:1184 [E0002] | the lockowner publish-or-free idiom — a refcount hand-off the model cannot see |
| blocklayout.c:320, :440 [E0007] | `bl_submit_bio()` returns its param or ERR_PTR and the callers discard it; no annotation spells "returns its argument" |
| nfs4file.c:181, :184 [E0008+E0002] | the `goto retry` loop re-allocates before every use; slot tracking is not loop-carried |
| nfs4xdr.c:3020 ×2, :3021 [E0008+E0002] | the krealloc null-check-and-reuse pattern reads as a double-free; the rule boundary is latent in the netlink kernel.json too |

## Leads

| lead | what | where recorded |
|---|---|---|
| ACPI S5 poweroff WARN (not NFS) | v7.4-rc4 allmodconfig under QEMU 11.1.2: `poweroff -f` reaches "reboot: Power down", then the poweroff task exits with IRQs disabled — WARN at kernel/exit.c:906, `do_exit` — and QEMU never exits; seen once, in fuzz-boot run 20261222T113026Z | [the N4 decision log](../analysis-status.md#decision-log), trap 11. Needs a reproduction and a check against mainline ACPI before it is a finding; if pursued it belongs in a general-kernel record, not this corpus |

## Owed to the netlink corpus

Found by this corpus's adjudication, flagged, deliberately not fixed
here ([the N3 notes](../analysis-status.md#n3-notes-for-the-netlink-corpus)):

- `kvfree_call_rcu` in `rules/kernel.json` frees parameter 1, not 0 —
  every `kfree_rcu` free is invisible to the netlink scan.
- `genlmsg_multicast_netns` consumes parameter 2, not 1 (this
  corpus's `rules/nfs.json` carries the corrected row).
- the krealloc modeling boundary (`frees: 0` + `returns: alloc`) is
  latent in kernel.json the same way it was here.
- the main tree's `nix/tests/inet-diag-stock-reuse.nix` references a
  patch file that was never committed, so `nix flake check` breaks on
  `main`.

## The vehicle

The KASAN+KCOV fuzz kernel (N4-T01, done 2026-12-22) boots the
microVM in ~23s with the full NFS set client and server; the
`vm-nfs-fuzz-boot` check is green. It exists to give C1 (and future
findings) runtime reproduction, and to feed N4-T02's
crasher-collection loop and the N5+ capture corpus. The eleven
allmodconfig boot traps it pinned along the way are recorded in the
decision log, not here — they are engineering, not findings.

## Report numbers

| report | findings | review | fp |
|---|---|---|---|
| N2 first report (2026-12-19) | 2,470 | 73 | 2,397 |
| after the N3 postfilter shapes + 1 rules fix | 2,468 | 11 | 2,457 |
| on the C1-patched tree (2026-12-21) | 2,467 | 10 | 2,457 |

The pinned queues and coverage diffs live in posting 1's
[verify/](kernel-postings/1-try-migration-fattr-leak/).
