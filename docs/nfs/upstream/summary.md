# Upstream NFS bug summary

Consolidated 2026-12-22 — the first summary this corpus owes (the
scaffold's decision: one is owed when N3's first adjudicated findings
exist, and C1 was adjudicated 2026-12-19). Upstream-state claims use
the pin (torvalds v7.4-rc4 `b6a9fa34ce41`) and each report's recorded
HEAD checks; the lore duplicate search for C1 was done by hand in a
browser on 2026-12-22 and found no duplicate (recorded in
[posting 1](kernel-postings/1-try-migration-fattr-leak/)).

**Inventory (2026-12-22):** one real finding — [C1](kernel-try-migration-fattr-leak/), sent as
[kernel posting 1](kernel-postings/1-try-migration-fattr-leak/) on
2026-12-22; ten by-design rows (closed, the corpus's tolerance evidence);
one non-NFS side lead from the fuzz-kernel work. The first scan's queue
settled at 2,468 findings, 11 review rows, 2,457 proven false
positives. Everything unsent stays unsent until the user says so.

## The finding

| finding | state | next step |
|---|---|---|
| [C1 — fattr cleanup on allocation failure in nfs4_try_migration()](kernel-try-migration-fattr-leak/) | [Posting 1](kernel-postings/1-try-migration-fattr-leak/) is a single `[PATCH]`. **Sent to linux-nfs 2026-12-22 15:40 PST** ([thread](https://lore.kernel.org/linux-nfs/20261222234024.3373473-1-dave.seddon.ca@gmail.com/)). | Watch for replies. Expect little before January; no ping before the week after 2027-01-04. |

The borrIR scan flagged an fattr leak. Inspection showed that cleanup
also reads an uninitialized field on some allocation failures. Freeing
the local `fattr` handles both cases. The patched scan drops the E0007
leak diagnostic. Neither failure has been reproduced in a running kernel.

The patch names both introducing commits in `Fixes:` trailers and omits
stable Cc. Trees without `37ffe06537af` lack the local variable and need
an adjusted backport.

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
`vm-nfs-fuzz-boot` check is green. It gives C1 (and future findings)
runtime reproduction, and it carries the crasher-collection loop
(N4-T02, done 2026-12-31: one boot per case, each crash signature
recorded once, the next boot whatever the last did), which the N5+
capture corpus follows. The eleven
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
