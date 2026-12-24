# Kernel posting 7 — x25_accept() exit that does not free the skb (BN2)

**Not sent. Reopened 2026-12-24 and held until net-next reopens** (Dave's
decision). It is still not a bug: the exit looks unreachable. Dave wants the
cleanup ready anyway, with the mail saying at the top that the exit is not
thought reachable. net-next is closed until 2027-01-04; sending needs Dave's
explicit word then.

Drafted 2026-12-23, changelog revised 2026-12-24. One [patch](0001-net-x25-free-the-skb-on-the-no-socket-exit-in-x25_ac.patch)
for net-next. [send.sh](send.sh) only does a dry run.

## Revision of 2026-12-24

The C change is the same. Only the changelog changed:

- It now opens with "I do not think this exit can be reached today. This is
  a cleanup, not a fix for something a user can hit."
- "so the exit is complete" is gone. The exit still skips
  `sk_acceptq_removed()`, and the changelog now says the backlog count is
  left as it is.
- It gives the reason to bother: static analysers report this line. borrIR
  reported the missing free; the 2024 SVACE patch was on the same line but
  for a NULL `skb`, a different worry.

**Subject** `[PATCH net-next] net/x25: free the skb on the no-socket exit in x25_accept()`

The [BN2 note](../../kernel-x25-accept-skb-not-freed.md) has the finding.
`x25_accept()` dequeues an skb and returns `-EINVAL` if `skb->sk` is NULL
without freeing it. I could not find a way to reach that exit, and the mail
says so: it is offered as a cleanup, with no `Fixes:` tag.

## Recipients

To `netdev@vger.kernel.org`. Cc Martin Schiller, David Miller, Eric Dumazet,
Jakub Kicinski, Paolo Abeni, Simon Horman and `linux-x25@vger.kernel.org`
(all from `scripts/get_maintainer.pl --no-keywords`), plus Mikhail Lobanov
(author of the 2024 patch on the same line) and Farid Zakaria (author of
borrIR).

## Decisions on 2026-12-23

- **Cleanup, not a fix.** No `Fixes:`, no stable, net-next. The changelog
  gives the reasons the exit looks unreachable.
- **The 2024 patch is cited** with a `Link:` trailer, and Eric's reply to it
  is linked under `---`. That patch added a NULL check on `skb` and was
  turned down. This one adds no check.
- **One question:** would they rather drop the check. That may be the better
  patch, and the mail offers it.
- borrIR is named with its URL. One disclosure sentence under `---`.

## Why it was closed on 2026-12-23

These points still hold and are why the mail claims so little.

- The second review on 2026-12-23 says hold this one: no reachable bug
  shown, and the accept-backlog accounting on that exit is unresolved. I
  agree.
- This may get the same answer as the 2024 patch: not worth the churn. It is
  the weaker of the two drafts and I would send the mesh one first.
- net-next usually closes over the merge window and the holidays. Check the
  status before posting; a cleanup should wait until it reopens.

## Checks

Based on net-next `52ea7895c537` (2026-12-22). Exported from local branch
`bn2-free-v2` (`279f4f071556`) in `~/Downloads/linux`; `bn2-free` (`201ba77873d4`) is the 2026-12-23 text with the same diff.
Before sending, rebase on the net-next tip of that day and repeat the checks. `x25_accept()` is byte-identical in v7.4-rc4,
net-next and wireless-next.

| Check | Result |
|---|---|
| `git am` on net-next `52ea7895c537`, 2026-12-23 | Applies; same tree as `bn2-free`. |
| `scripts/checkpatch.pl --no-tree --strict` | [0 errors, 0 warnings, 0 checks](verify/checkpatch.txt) |
| [send.sh](send.sh) | [Dry run passed](verify/dry-run.txt): one mail, To netdev, nine Cc. Contacts no server. |
| Accept tests on v7.4-rc4, unpatched and patched | [stock](verify/table-v7.4-rc4-stock.txt) and [fixed](verify/table-v7.4-rc4-fixed.txt): 11 pass, 1 skipped (needs the debug kernel), no kmemleak report. |
| Debug kernel with a counter for `skb->sk == NULL` | [12/12](verify/table-v7.4-rc4-debug.txt). The counter stayed at 0 in the eleven normal cases. The forced case (X12) leaks 2 objects. [With the patch](verify/table-v7.4-rc4-debug-fixed.txt) it leaks none, 12/12. |
| lore (NNTP, 2026-12-23) | No open patch for this exit. Martin Schiller answered X.25 mail in December 2026. |

## References

- [Mikhail Lobanov, 2024-03-13, the earlier patch on this line](https://lore.kernel.org/linux-x25/20240313132214.48716-1-m.lobanov@rosalinux.ru/)
- [Eric Dumazet's reply](https://lore.kernel.org/linux-x25/CANn89iLfExAa7T+0bjyBHdbwrF-77SF+QaMHpy-tg7dYEp0YKQ@mail.gmail.com/)
- `f2b0b5210f67` ("net/x25: Fix to not accept on connected socket")
- [borrIR](https://github.com/fzakaria/borrir)
