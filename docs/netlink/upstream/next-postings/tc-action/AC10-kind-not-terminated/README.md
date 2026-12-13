# AC10: a name that fills the buffer is copied without a NUL (action kind, pedit header, ct nat range, ematch name)

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC10.

## The bug

`char k[FILTER_NAMESZ]` (16) is not initialised and `strncpy(k, *argv, sizeof(k) - 1)` copies 15 bytes with
no terminator. `get_action_kind()`, the error message and `strlen(k)` then read `k[15]` and beyond.
Same in `tc_action_gd()` and `tc_act_list_or_flush()`; `parse_action()` already clears its copy.

The same copy into an uninitialised buffer is in `parse_munge()` (m_pedit.c, 16 bytes), `ct_parse_nat_addr_range()` and
`ct_parse_nat_port_range()` (m_ct.c, 64 bytes) and `parse_tree()` (m_ematch.c, 64 bytes).

Fix: initialise the six arrays (`= {}`). 4 file(s), +6/-6.

Patch: `0001-tc-initialise-the-buffers-that-strncpy-fills.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, plain and ASan: `tc actions ls action aaaaaaaaaaaaaaaaaaaa` -> `bad action aaaaaaaaaaaaaaa`, rc 0; the get form -> `Error: non existent action: aaaaaaaaaaaaaaa`, rc 255.
- **The overread was not observed**: in every run, including three `-batch` files meant to dirty the stack, the byte at `k[15]` was 0, and ASan does not report uninitialised reads. The bug is by inspection.
- Patched: same output; `ls action gact` and `get action gact index 3` unchanged.
- The four added sites (2026-11-28), stock, plain and ASan, with an 80-byte word: `action pedit munge <80 a> set 1`, `action ct commit nat src addr <80 a>`, `... port <80 a>`, `basic match '<80 a>(u8 at 0 eq 1)'` and their well-formed forms: output byte-identical, stock and patched; no ASan report (same reason). By inspection.
- checkpatch: clean. No `Fixes:`: the `strncpy` is import era.

## Assessment

- Size: XS obvious
- Repro: inspection only
- Output change: none
- Related: AC6 (same function). Touches m_pedit.c, m_ct.c and m_ematch.c; no textual conflict with any other drafted patch.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `strncpy(buf, src, sizeof(buf) - 1)` into a buffer that is not initialised, then used as a string.

Search: `git grep -nE 'strncpy\(' origin/main -- ':!include/uapi' '*.c' '*.h'` (46 calls); the declaration of each destination was read.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:638, 785/800 | this patch | by reading |
| tc/m_pedit.c:538 `k[FILTER_NAMESZ]` in `parse_munge()` | SAME BUG | by reading; ran an 80-byte name, nothing visible |
| tc/m_ct.c:41, 76 `SPRINT_BUF(buffer)` | SAME BUG (63 bytes or more) | by reading; ran, nothing visible |
| tc/m_ematch.c:227 `buf[64]` | SAME BUG (63 bytes or more) | by reading; ran, nothing visible |
| ip/iproute.c:846, 869 `SPRINT_BUF(b1)`, hostname from `format_host_rta_r()` | SAME BUG, another tool: only a resolved name of exactly 63 bytes (`ip -r route`) | by reading |
| tc/m_action.c:249/251; tc_qdisc.c, tc_class.c, tc_filter.c, tc_exec.c:96, f_fw.c:99, f_u32.c:1168, m_mirred.c:197; ip/iproute_lwtunnel.c:1193; lib/bpf_glue.c; misc/ss.c | already guarded (buffer cleared or `= {}`) | by reading |
| genl/genl.c:85, tc/tc.c:181, tc/m_action.c:132, tc/tc_exec.c:73, misc/lnstat_util.c:120 | already guarded (`calloc`) | by reading |
| lib/utils.c:1247, misc/lnstat_util.c:148 | already guarded (terminated on the next line) | by reading |
| lib/utils.c:883 `get_ifname()`, tc/m_ematch.c:76, tc/em_ipset.c:134, misc/lnstat_util.c:233, ip/iproute.c:851 | already guarded (the source is known to be shorter than the count) | by reading |
| tc/em_u32.c:83 | different semantics (copies len + 1 from a `strdup`ed string) | by reading |

Result: widened (+4 sites: m_pedit.c:538, m_ct.c:41 and 76, m_ematch.c:227). Follow-up: ip/iproute.c:846, 869.

Unsent.
