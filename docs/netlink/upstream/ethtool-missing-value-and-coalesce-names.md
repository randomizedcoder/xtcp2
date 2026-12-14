# ethtool bugs: parameters missing their value read a NULL, and `-c` misnames four coalescing keys

**Status:** Found by the W5d `ethtool` capture rows
([coverage-status.md](../coverage-status.md#w5d-ethtool), rows `ethring/ng-017`
and every `ethcoal` row's `show.out`). Checked again on 2026-11-01 against the
latest code:
- ethtool `master` `bae2dbd` (v7.2-5-gbae2dbd, `~/Downloads/ethtool-upstream`): both bugs present;
- `~/Downloads/net-next` at `46fec1c3029b`: the netdevsim selftest still expects the wrong names.

Fixed and tested in a scratch clone. Postings 2-4 not yet sent. Posting 1:

- 2026-11-01: v1 sent
  ([lore](https://lore.kernel.org/netdev/20261102023919.1472495-1-dave.seddon.ca@gmail.com/)).
- 2026-11-02: Andrew Lunn asked for one patch per Fixes tag ("changes look
  O.K."). v2 (cover + 2, `ethtool/1-missing-value-v2/`) sent 10:51 -0800 as a
  new thread, since netdev wants new versions in a new thread
  ([lore](https://lore.kernel.org/netdev/20261102185122.1357927-1-dave.seddon.ca@gmail.com/)).
- 2026-11-03: Andrew gave `Reviewed-by` on v2 2/2 (cable_test). Nothing on
  1/2 yet; Michal hasn't replied; not applied (ethtool git unchanged). If a
  v3 is needed, add the Reviewed-by to 2/2 by hand.

The plan (2026-11-01) splits the five-patch series into four small postings after the
[pushback review](pushback-review-2026-11-01.txt): each fix goes on its own,
the kernel selftest goes before the rename, and the tests follow once the fixes
are in. Earlier: v2 messages trimmed after the
[email review](email-review-2026-11-01.txt); recipients checked in the
[recipient review](recipient-review-2026-11-01.txt). The v2 series is kept in
[`ethtool/archive-2026-11-01-v2-5-patch-series/`](ethtool/archive-2026-11-01-v2-5-patch-series/).

Two process points from the current `Documentation/process` in net-next:
- **No `Signed-off-by`.** `coding-assistants.rst` says an AI must not add
  `Signed-off-by`, so Claude added none. The user added theirs on 2026-11-01
  after reviewing ([Sending it](#sending-it)).
- **Disclosure: an `Assisted-by: Claude:claude-opus-5-5` trailer** on every
  patch, plus one line below each patch's `---` ("Claude found the issue while
  porting the code from C to Go, and drafted the patch; I reviewed it and take
  responsibility for it") and in the tests cover letter. `coding-assistants.rst`
  doesn't define the tag, and checkpatch reports it ("Non-standard
  signature", "Unrecognized email address"), but maintainers accept it:
  - the iproute2 fix landed with exactly this trailer
    ([iproute2 doc](iproute2-bond-partner-state-width.md));
  - Michal merged five ethtool commits with `Assisted-by: Claude:claude-sonnet-4.6`
    (e.g. `8eeace0`);
  - thousands of net-next commits from 2026 carry it, mostly in the `Claude:<model>` form.

**Postings** (`git format-patch` output in [`ethtool/`](ethtool/)), in sending order:

| Posting | Patch | Fixes |
|---|---|---|
| [`1-missing-value/`](ethtool/1-missing-value/) | `[PATCH ethtool] netlink: require a value for hds-thresh and the TDR parameters`: 6 lines in `rings.c` and `cable_test.c`; sent 2026-11-01 ([lore](https://lore.kernel.org/netdev/20261102023919.1472495-1-dave.seddon.ca@gmail.com/)) | `66e5dcf295c0`, `9561db9b76f4` |
| [`2-selftest/`](ethtool/2-selftest/) | `[PATCH net-next] selftests: netdevsim: ethtool-coalesce: accept plural frame names`: must land before posting 3 | |
| [`3-coalesce-names/`](ethtool/3-coalesce-names/) | `[PATCH ethtool] netlink: coalesce: print the names -C accepts`: 8 lines in `coalesce.c`, links to posting 2 | `7483f9cef76e`, `8cee2091ae2a` |
| [`4-tests/`](ethtool/4-tests/) | `[PATCH ethtool 0/2] test: check error messages and netlink reply output`: the two test patches, on top of postings 1 and 3, sent once those are in | |

Why four postings and not one series ([pushback review](pushback-review-2026-11-01.txt)):
the fixes are 14 lines and explain themselves; the tests are 220 lines of new
harness for the maintainer to own; the JSON key change needs the kernel
selftest to accept both spellings *first*, because NIPA runs it; and bundling
made the trivial fixes wait on the JSON argument.

Test results: [`ethtool/test-results-2026-11-01-v3.txt`](ethtool/test-results-2026-11-01-v3.txt).

## Contents

- [Summary](#summary)
- [Bug 1: a parameter missing its value reads a NULL](#bug-1-a-parameter-missing-its-value-reads-a-null)
- [Bug 2: `-c` prints `rx-frame-low` where `-C` takes `rx-frames-low`](#bug-2--c-prints-rx-frame-low-where--c-takes-rx-frames-low)
- [Still present in the latest code](#still-present-in-the-latest-code)
- [The test-first approach](#the-test-first-approach)
- [Results](#results)
- [How to run it](#how-to-run-it)
- [Review before sending: what maintainers will ask](#review-before-sending-what-maintainers-will-ask)
- [What it means for xtcp2](#what-it-means-for-xtcp2)
- [Sending it](#sending-it)

## Summary

| | Bug 1 | Bug 2 |
|---|---|---|
| What | 5 value-taking parameters have `min_argc` 0, so a trailing one hands its parser `argv`'s terminating NULL | netlink `-c` prints 4 coalescing keys singular (`rx-frame-low`); `-C` only takes plural (`rx-frames-low`) |
| Seen as | `ethtool (-G): invalid value '(null)' for parameter 'hds-thresh'` | `-c` field names aren't ones `-C` accepts: `unknown parameter 'rx-frame-low'` |
| Severity | Low: the right exit code (1), no configuration request is sent, but the message is wrong and `printf("%s", NULL)` is undefined behavior | Low: a usability bug, but the fix changes 4 JSON keys and breaks a kernel selftest unless that is updated too |
| Since | `--cable-test-tdr` in 5.8 (2020); `hds-thresh` in 6.15 (2025) | 5.8 (2020) text, 6.2 (2022) JSON; a regression of a 2019 fix |
| Fix | `min_argc = 1` on the 5 entries | print the plural names (4 lines) |
| Who to tell | Michal Kubecek (ethtool maintainer); Taehee Yoo and Andrew Lunn wrote the entries | Michal Kubecek; Maxim Georgiev (JSON); the selftest needs a net-next patch (Jakub Kicinski, NETDEVSIM) |

Neither bug is a vulnerability under `threat-model.rst`: ethtool parses its own
command line with the user's own privileges, and the bad read is the NULL
`argv[argc]`, which is always there.

## Bug 1: a parameter missing its value reads a NULL

### Where

| File:line (`bae2dbd`) | What |
|---|---|
| `netlink/rings.c:202-206` | `hds-thresh`: `.handler = nl_parse_direct_u32, .min_argc = 0` |
| `netlink/cable_test.c:541-566` | `first`, `last`, `step` (`nl_parse_direct_m2cm`) and `pair` (`nl_parse_direct_u8`): no `.min_argc`, so 0 |
| `netlink/parser.c:1081-1086` | `nl_parser()` consumes the parameter name, then checks `nlctx->argc < parser->min_argc`. With `min_argc` 0 that never fires |
| `netlink/parser.c:187-206`, `211-230`, `235-256` | each handler reads `*nlctx->argp` (the NULL at `argv[argc]`), then does `argp++` and `argc--` |
| `netlink/netlink.h:54` | `nlctx->argc` is `unsigned int`, so that `argc--` wraps from 0 to `UINT_MAX` |
| `netlink/parser.c:99-102`, `63-64` | `parse_u32()` and `parse_float()` return `-EINVAL` on NULL, so the run stops there |
| `netlink/parser.c:42` | `parser_err_invalid_value()` prints the NULL with `'%s'` |

### Why it is wrong

Every other value-taking entry in `netlink/*.c` has `min_argc = 1`, and for
those the parser prints `no value for parameter 'rx'`. For these five, the
value handler runs with no value. It is only safe by accident: the value
parsers reject NULL, and the wrapped `argc` is never used again. The user
still sees a wrong message, built from `printf("%s", NULL)`, which C leaves
undefined. glibc happens to print `(null)`.

### Who sees it

Anyone who leaves the value off. Exit code 1 and no configuration request is sent,
both before and after the fix; only the message changes. Reproduced on the
host with the `bae2dbd` binary (the parse fails before anything is sent, so
the device doesn't matter):

```text
$ ethtool -G lo hds-thresh
ethtool (-G): invalid value '(null)' for parameter 'hds-thresh'
$ ethtool -G lo rx                       # a correct entry, for contrast
ethtool (-G): no value for parameter 'rx'
$ ethtool --cable-test-tdr lo first 1 last
ethtool (--cable-test-tdr): invalid value '(null)' for parameter 'last'
```

(`first`, `step` and `pair` alone print the same.)

### How it got in

| Commit | Date | Author | Change |
|---|---|---|---|
| `9561db9b76f4` "Add cable test TDR support" | 2020-07-05 (v5.8) | Andrew Lunn | `tdr_params[]` with no `min_argc` |
| `66e5dcf295c0` "ethtool: Add support for configuring hds-thresh" | 2025-04-08 (v6.15) | Taehee Yoo | `hds-thresh` with an explicit `.min_argc = 0`, the only explicit 0 in the tree |

### Is this the only one? The `min_argc` audit

A script ([`minargc_audit.py`](#how-to-run-it)) lists every `param_parser`
entry in `netlink/*.c` with its handler and `min_argc`:

| Handler | `min_argc` 1 | 0 or left out |
|---|---|---|
| `nl_parse_direct_u32` | 59 | **1** (`hds-thresh`) |
| `nl_parse_direct_m2cm` | 0 | **3** (`first`, `last`, `step`) |
| `nl_parse_direct_u8` | 1 | **1** (`pair`) |
| `srss_parse_flag` (`default`, `delete`) | 0 | 2: flags, take no value, correct |
| `stats_parse_all_groups` (`--all-groups`) | 0 | 1: a flag, correct |
| the other 15 handlers | 51 | 0 |

So patches 1 and 2 cover every value-taking entry without `min_argc`.

## Bug 2: `-c` prints `rx-frame-low` where `-C` takes `rx-frames-low`

### Where

| File:line (`bae2dbd`) | What |
|---|---|
| `netlink/coalesce.c:72-86` | `show_u32("rx-frame-low", "rx-frame-low:\t", …)`, and the same for `tx-frame-low`, `rx-frame-high` and `tx-frame-high`. The first string is the JSON key, the second the text label |
| `netlink/coalesce.c:229` and on (`scoalesce_params[]`) | `-C` takes `rx-frames-low` etc. |
| `ethtool.c:2462`, `2474`; `6040`, `6042` | the ioctl `-C` table and the usage text: plural |
| `ethtool.c:1502` | the ioctl `-c` dump: `"rx-frames-low: %u\n"`, plural |
| `ethtool.8.in:187-194` | the man page: `rx\-frames\-low` etc., plural |

The other 18 coalescing keys print the name `-C` takes.

### Why it is wrong

`-c` output is meant to be readable as `-C` input. Live on netdevsim (W5d row
`ethcoal/pw-042`, `show.out`):

```text
rx-usecs-low:	0
rx-frame-low:	0
tx-usecs-low:	0
tx-frame-low:	0
```

```text
$ ethtool -C eth0 rx-frame-low 10
ethtool (-C): unknown parameter 'rx-frame-low'
```

### How it got in: a regression of a 2019 fix

| Commit | Date (tag) | Author | Change |
|---|---|---|---|
| `66501a7e93de` "ethtool: fix up dump_coalesce output to match actual option names" | 2019-03-01 (v5.1) | Nicholas Nunley; reviewed by Michal Kubecek | ioctl `-c`: singular to plural. "This inconsistency could lead to some confusion if a user attempts to set the coalesce settings by matching the output" |
| `7483f9cef76e` "netlink: add netlink handler for gcoalesce (-c)" | 2020-05-29 (v5.8) | Michal Kubecek | the new netlink `-c` uses the old singular labels again |
| `8cee2091ae2a` "JSON output support for Netlink implementation of --show-coalesce option" | 2022-12-14 (v6.2) | Maxim Georgiev | the singular labels become JSON keys |
| `c62310eb2999` "ethtool: Fix JSON output for IRQ coalescing" | 2025-01-22 (v6.14) | Michael Edwards; reviewed by Jakub Kicinski | **precedent**: renamed the `rx`/`tx` JSON keys to `adaptive-rx`/`cqe-mode-rx` "to match the keys used to set the corresponding settings" |

### Who sees it, and what the fix breaks

Everyone on the netlink path: ethtool 5.8 or later on a kernel with
netlink coalescing support. Netlink falls back to ioctl only when the kernel lacks it, and the
ioctl output is already plural, so today the same machine can print either
spelling depending on the path.

The fix changes four text labels and four `--json` keys. Known consumers of
the singular spelling:

| Consumer | Effect | Handled by |
|---|---|---|
| `tools/testing/selftests/drivers/net/netdevsim/ethtool-coalesce.sh` (net-next) | `SETTINGS_MAP` maps `rx-frames-low` to `rx-frame-low` to read `-c` back. With the fixed ethtool, 4 reads come back empty: **FAILED 20/22 checks** | the net-next selftest patch: match `rx-frames?-low` |
| xtcp2's own W5d oracle | pins the singular JSON keys | [What it means for xtcp2](#what-it-means-for-xtcp2) |
| scripts parsing `ethtool -c` / `--json -c` | must accept both | release note (maintainer's call) |

## Still present in the latest code

| Check (2026-11-01) | Result |
|---|---|
| ethtool `master` `bae2dbd`: `rings.c:205` `.min_argc = 0` | present |
| ethtool `master`: `cable_test.c` TDR entries without `min_argc` | present |
| ethtool `master`: `coalesce.c:72-86` singular | present |
| ethtool `origin/next` | no commits beyond `master` |
| Binary built from `bae2dbd`, run on the host | `invalid value '(null)'` for all 5 parameters |
| net-next `46fec1c3029b`: `ethtool-coalesce.sh:29-33` | still maps to the singular names; last change `4d2cbd620a7f` (SIGPIPE flake, 2026-08-08) |
| `~/Downloads/linux` | same selftest file |

## The test-first approach

ethtool's own tests are `test-cmdline` (command lines in, exit code out, run
through the real parser) and `test-features` (ioctl only, built without
netlink). In `test-cmdline`, netlink init succeeds with a fake family, and
the stubbed `nlsock_sendmsg()` exits 0 once parsing is done. So the netlink
parser can be exercised, but output printing can't, and only exit codes are
compared.

### Posting 4, patch 1: `test_cmdline_err()` and an error-message table (`test-cmdline.c`)

Exit codes can't tell bug 1 apart from the correct behavior, since both exit 1.
`test_cmdline()` becomes a wrapper for `__test_cmdline(args, err_fd)`. The new
`test_cmdline_err(args, buf, len)` points stderr at a `tmpfile()` and copies
it out. Each row must give the stated exit code, its stderr must contain
`err`, and stderr must never contain `(null)`:

| description | args | expected rc | expected stderr contains |
|---|---|---|---|
| positive: each correct -G entry reports its missing value (10 rows) | `-G devname rx` … `rx-push` | 1 | `no value for parameter '<name>'` |
| negative: bare hds-thresh (**red before posting 1**) | `-G devname hds-thresh` | 1 | `no value for parameter 'hds-thresh'` |
| corner: hds-thresh last after a valid pair (**red before posting 1**) | `-G devname rx 1 hds-thresh` | 1 | `no value for parameter 'hds-thresh'` |
| negative: a non-number | `-G devname hds-thresh foo` | 1 | `invalid value 'foo' for parameter 'hds-thresh'` |
| boundary: 0 | `-G devname hds-thresh 0` | 0 | (empty) |
| boundary: u32 max | `-G devname hds-thresh 4294967295` | 0 | (empty) |
| boundary: u32 max + 1 | `-G devname hds-thresh 4294967296` | 1 | `invalid value '4294967296' …` |
| positive: other subcommands keep reporting it | `-C devname rx-usecs`, `-L devname combined`, `-A devname rx` | 1 | `no value for parameter '<name>'` |

`--cable-test-tdr` can't be reached here. `nl_cable_test_tdr()` returns
before parsing when the `monitor` multicast group is missing, and the test
build's fake family has none. The TDR fix was checked by hand on the host
instead, and posting 1 says so below its `---`.

### Posting 4, patch 2: `test-coalesce.c`, reply printing

This is a new test program, built only with netlink. It builds a
`COALESCE_GET` reply with libmnl (a header nest for `dev0` plus one u32
attribute), runs `coalesce_reply_cb()` on it with stdout redirected to a
`tmpfile()`, and checks what was printed:

| description | mode | attribute = value | expected output contains | must not contain |
|---|---|---|---|---|
| positive: a key that was always right | text | `RX_MAX_FRAMES` = 1 | `rx-frames:\t1\n` | |
| positive: a low key that was always right | text | `RX_USECS_LOW` = 2 | `rx-usecs-low:\t2\n` | |
| negative: the 4 misnamed keys (**red before posting 3**) | text | `RX/TX_MAX_FRAMES_LOW/HIGH` = 3..6 | `rx-frames-low:\t3\n` … `tx-frames-high:\t6\n` | `rx-frame-low` … |
| boundary: u32 max (**red**) | text | `TX_MAX_FRAMES_HIGH` = 4294967295 | `tx-frames-high:\t4294967295\n` | |
| positive: JSON control | json | `RX_MAX_FRAMES` = 1 | `"rx-frames": 1` | |
| negative: the 4 misnamed JSON keys (**red**) | json | as above | `"rx-frames-low": 3` … | `rx-frame-low` … |
| boundary: zero (**red**) | json | `TX_MAX_FRAMES_HIGH` = 0 | `"tx-frames-high": 0` | |

### The fixes

- Posting 1: `rings.c`, `.min_argc = 0` becomes `1`; `cable_test.c`, adds
  `.min_argc = 1` to the four TDR entries.
- Posting 3: `coalesce.c`, four `show_u32()` calls get the plural key and label.

## Results

Every posting was built and run through `make check` in its own worktree on
`bae2dbd`, on the v3 hashes, recorded in
[`test-results-2026-11-01-v3.txt`](ethtool/test-results-2026-11-01-v3.txt):

| Tree | test-cmdline | test-coalesce | `make check` |
|---|---|---|---|
| `bae2dbd` master | PASS | (absent) | 0 |
| + posting 1 (`5bfa013`) | PASS | (absent) | 0 |
| + posting 3 (`520dff3`) | PASS | (absent) | 0 |
| postings 1 + 3 + tests patch 1 (`8bf9d4a`) | PASS | (absent) | 0 |
| postings 1 + 3 + tests patches 1 and 2 (`9250b5a`) | PASS | PASS | 0 |
| master + posting 4 only, no fixes (red, `4259225`) | **FAIL**: 2 rows (`hds-thresh`, `rx 1 hds-thresh`), both printing `invalid value '(null)'` | **FAIL**: 10 rows, e.g. got `"rx-frame-low": 3` | 2 |

- **Warnings:** the same three on every tree, none new: two obsolete-macro
  notes from `configure.ac` and the existing `netlink/monitor.c:234` unused
  `argc`.
- **checkpatch** (`--strict --no-signoff`, net-next's script; `--no-tree` for
  the ethtool patches, from the kernel tree for the selftest): only the
  `Assisted-by` trailer (accepted in practice, see Status), "Unknown commit
  id" for the `Fixes:` lines when run without a tree, and ethtool-convention
  items on tests patch 2 (no SPDX line, `uint*_t`, no MAINTAINERS file).
- **v3** changed only the commit messages and the posting structure; the
  diffs are those of v2. The netdevsim matrix below is from the v2 run and
  was not rerun, since `coalesce.c` and the selftest diff are unchanged.

Live on the workbench VM (kernel 7.3.0, netdevsim), running the real
selftest:

| ethtool | current `ethtool-coalesce.sh` | patched `ethtool-coalesce.sh` (posting 2) |
|---|---|---|
| `bae2dbd` (unfixed) | PASSED all 22 checks | PASSED all 22 checks |
| with the `coalesce.c` fix (posting 3) | **FAILED 20/22 checks** | PASSED all 22 checks |

With the fix, `ethtool -C $dev $(ethtool -c $dev | awk … /frames-low/ …)`
round-trips: rc 0, values updated.

## How to run it

```bash
S=<scratch dir>
git clone --shared ~/Downloads/ethtool-upstream $S/eth && cd $S/eth
E=~/Downloads/xtcp2/docs/netlink/upstream/ethtool
git checkout -b series bae2dbd
git am $E/1-missing-value/*.patch $E/3-coalesce-names/*.patch $E/4-tests/000[12]-*.patch
MNL=$(nix build --no-link --print-out-paths nixpkgs#libmnl.dev)
nix shell nixpkgs#{autoconf,automake,libtool,pkg-config,gcc,gnumake} -c sh -c '
  export ACLOCAL_PATH=$(dirname $(dirname $(readlink -f $(which pkg-config))))/share/aclocal
  export PKG_CONFIG_PATH='"$MNL"'/lib/pkgconfig
  ./autogen.sh && ./configure && make -j8 && make check'
# red: the tests alone
git checkout -b tests-only bae2dbd && git am $E/4-tests/000[12]-*.patch
# then rerun make check; read test-cmdline.log and test-coalesce.log
```

The audit script lists every `param_parser` entry with its handler and
`min_argc`, printing the ones at 0 or left out:

```python
import re, sys, glob
for f in sorted(glob.glob(sys.argv[1] + "/netlink/*.c")):
    src = open(f).read()
    for m in re.finditer(r"static const struct param_parser (\w+)\[\] = \{(.*?)\n\};", src, re.S):
        for e in re.finditer(r"\{\s*(\.arg.*?)\n\t\}", m.group(2), re.S):
            b = e.group(1)
            h = re.search(r"\.handler\s*=\s*(\w+)", b)
            ma = re.search(r"\.min_argc\s*=\s*(\d+)", b)
            if not ma or ma.group(1) == "0":
                print(f, m.group(1), re.search(r'\.arg\s*=\s*"([^"]+)"', b).group(1), h and h.group(1))
```

The selftest matrix: copy both `ethtool` binaries, `ethtool-coalesce.sh` (current
and patched) and `ethtool-common.sh` into the workbench guest, and run
`PATH=<dir of the binary>:$PATH bash ./ethtool-coalesce.sh` from each script's
directory.

## Review before sending: what maintainers will ask

The full list, with evidence, is in the [pushback review](pushback-review-2026-11-01.txt).
The short form:

- **"Bug 1 exits 1 either way, so why bother?"** The message is wrong and
  inconsistent with the other 59 value-taking entries; the fix is one line per
  entry. Posting 1 says plainly that only the message changes.
- **"Why not make the handlers check for NULL?"** `min_argc` is the parser's
  mechanism for this, and every other entry uses it.
- **"Posting 3 breaks JSON consumers."** It does, and the message says so in
  its own paragraph. JSON `-c` exists only on the netlink path (the ioctl
  `do_gcoalesce()` prints plain text), so JSON readers have only ever seen the
  singular names. Precedent: `c62310eb2999` renamed JSON coalescing keys to
  match `-C`, with `Fixes:` tags and Jakub's review, shipped in 6.14 NEWS as a
  Fix. Fallback if Michal wants the keys left alone: accept the singular names
  as `-C` aliases, or fix the text labels only. Not done; only if asked.
- **"Selftest first, or ethtool first?"** Selftest first. NIPA runs
  `vmksft-netdevsim`, which includes `ethtool-coalesce.sh`. Posting 2 accepts
  both spellings, so it is harmless on its own; posting 3 links to it and says
  it should go in first.
- **"Why a new test binary rather than more rows in test-cmdline?"**
  test-cmdline can't run reply callbacks. That is posting 4's argument to
  make, after the fixes are in; its `show()` helper would serve other
  `*_reply_cb()`s later.
- **"Is `--cable-test-tdr` tested?"** By hand only; posting 1 says so below
  its `---`.

## What it means for xtcp2

- `pkg/xtcpnl/xtcpnl_ws_ethtool_test.go:333-344` pins ethtool 7.1's singular
  JSON keys, and row `xtcpnl_ws_ethtool_test.go:842-847` tests that the
  singular key is accepted and the plural rejected. When the nix ethtool
  bump brings in a fixed ethtool, the O8 cross-version replay will flag the
  four keys. The oracle should then accept both spellings, version-gated,
  like the netdevsim selftest.
- Row `ethring/ng-017`'s captured `ip.err` holds the `(null)` message.
  After the fix it becomes `no value for parameter 'hds-thresh'`, and the
  replay will flag that too.
- The `min_argc` audit is a candidate for a generated negative row per
  value-taking parameter. W6's gcov loop would show the gap as
  `parser_err_min_argc()` never running for these entries.

## Sending it

Not done. When the user is ready, in this order:

1. **Review, then sign off.** Read each patch. Add your sign-off as the last
   trailer, after `Assisted-by:`, in each `.patch` file:

   ```bash
   cd ~/Downloads/xtcp2/docs/netlink/upstream/ethtool
   sed -i '/^Assisted-by:/a Signed-off-by: Dave Seddon <dave.seddon.ca@gmail.com>' [1-4]-*/000[12]-*.patch
   ```

   Editing the files is simpler than regenerating: `git am` drops the notes
   below each patch's `---`, and `git send-email` sends the files as they are.
2. **Posting 1**, missing values, any time: `git send-email 1-missing-value/*.patch`.
   Recipients are in the file: Michal Kubecek and netdev; Cc Taehee Yoo
   (wrote `hds-thresh`) and Andrew Lunn (wrote the TDR entries).
   `[PATCH ethtool]` targets `master`. Sent 2026-11-01 18:39 PST,
   Message-ID `20261102023919.1472495-1-dave.seddon.ca@gmail.com`
   ([lore](https://lore.kernel.org/netdev/20261102023919.1472495-1-dave.seddon.ca@gmail.com/)).
3. **Posting 2**, the kernel selftest, before posting 3:
   `git send-email 2-selftest/*.patch`. Recipients from `get_maintainer.pl`
   plus Michal. Note the lore link of the posted message. Only while net-next
   is open (https://netdev.bots.linux.dev/net-next.html): on 2026-11-01 it
   was closed until 2026-11-09.
4. **Posting 3**, coalesce names, once posting 2 is on lore: replace
   `<lore link>` in `3-coalesce-names/0001-*.patch` with it, then
   `git send-email 3-coalesce-names/*.patch`. Recipients: Michal and netdev;
   Cc Maxim Georgiev (wrote the JSON output), Jakub Kicinski (reviewed
   `c62310eb2999`, maintains netdevsim and the selftest) and Michael Edwards
   (wrote `c62310eb2999`).
5. **Posting 4**, the tests, after postings 1 and 3 are applied:
   `git send-email 4-tests/*.patch`. It applies on top of both.

Each disclosure line says "I reviewed it and take responsibility for it".
Make that true before sending.

**Send with `git send-email`, not Gmail.** Six drafts made through the Gmail
MCP on 2026-11-01 (one per email, since deleted) were stored as
`text/plain; format=flowed` plus a `text/html` part. `git am` on the stored
message fails with "corrupt patch": format=flowed strips the leading space
from every context line. Without the parameter the same message applies.
kernel.org lists also reject mail with HTML parts, and the Gmail web UI wraps
long lines and converts tabs (`Documentation/process/email-clients.rst`).
`sendemail.*` is configured for smtp.gmail.com with `confirm = never`, so
`git send-email` sends at once: run it with `--dry-run` first.
