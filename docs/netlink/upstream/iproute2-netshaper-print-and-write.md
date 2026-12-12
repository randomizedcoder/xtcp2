# iproute2 `netshaper` bugs: help says `get` but only `show` parses, `-j` is refused though its printers pass JSON keys, and a second `leaves` word drops the first — plus two `ip xfrm` leads

**Status (2026-12-06):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in this directory. Nothing goes to netdev until the user decides. No patch, no PR, no sign-off.
- **Source:** the local `~/Downloads/iproute2` checkout, `d7e038f9` (`v7.3.0-63-gd7e038f9`, which is `origin/main` at 2026-12-06). `netshaper/netshaper.c` is unchanged from `a3c19931` (`v7.3.0-27`, the P1–P14 pin), so its line numbers are upstream's. The kernel side is the local `~/Downloads/linux` checkout, `b6a9fa34ce41` (7.4.0-rc4, `net/shaper/shaper.c`).
- **How they were found:** a sweep for new bugs outside a conversion increment — the C1 width cross-check (every `rta_getattr_*`/`mnl_attr_get_*` call against the kernel's `nla_policy` map) and the C7 key scans of [bug-classes.md](bug-classes.md), run over the tools with no write-up. netshaper is one: added by `6f7779ad` (2025-10-07), first released in **v6.18.0**, with the parent/bw and group output of 2026-05-18 (`8c3177b1`, `e14b336a`) first released in **v7.2.0**.
- **Reachability:** found by reading; none has a row yet. The `net_shaper` genl family needs a 7.4-rc kernel, which no workbench guest has, and the only in-tree `.group` driver is netdevsim's stub. N1 and N2 need only the binary (they exit before any netlink); N4 and N5 can be pinned by crafted-reply rows (the genl-clones pattern) once a decoder exists; N3, N6 and N7 need the family present but not a shaper driver. Every finding was re-checked against `origin/main` before recording.

## Contents

- [Summary](#summary)
- [The findings](#the-findings)
  - [N1. `usage()` says `get`; only `show` parses](#n1-usage-says-get-only-show-parses)
  - [N2. There is no JSON mode, but the printers already pass keys](#n2-there-is-no-json-mode-but-the-printers-already-pass-keys)
  - [N3. `do_cmd` puts its error message on stdout](#n3-do_cmd-puts-its-error-message-on-stdout)
  - [N4. The `scope` key's value type varies](#n4-the-scope-keys-value-type-varies)
  - [N5. The parent's id prints as a bare `id`](#n5-the-parents-id-prints-as-a-bare-id)
  - [N6. A second `leaves` word drops the first set and leaks it](#n6-a-second-leaves-word-drops-the-first-set-and-leaks-it)
  - [N7. Repeated `handle` or `parent` words silently overwrite](#n7-repeated-handle-or-parent-words-silently-overwrite)
- [The kernel side: checked, and clean](#the-kernel-side-checked-and-clean)
- [The `ip xfrm` leads (X1, X2) — found by the xfrm increment](#the-ip-xfrm-leads-x1-x2--found-by-the-xfrm-increment)
- [Prioritized: what to fix first](#prioritized-what-to-fix-first)
- [Negative results, so nobody rescans](#negative-results-so-nobody-rescans)
- [What it means for goip](#what-it-means-for-goip)

## Summary

| # | Where | Class | Fault | Since |
|---|---|---|---|---|
| N1 | `usage()` / `main` | C10 | help says `COMMAND := { set \| get \| delete \| group }`, but `main` dispatches only `show`; `netshaper get …` is an unknown command after help told the user to type it | v6.18.0 |
| N2 | `main` | C5 | no `-j` at all — it is refused as an unknown option — although every printer already passes JSON keys, and every sibling genl tool has JSON | v6.18.0 |
| N3 | `do_cmd` | C10 | the error path prints `Kernel command failed: %d` with `printf` (stdout); `do_group` prints the same message to stderr | v6.18.0 |
| N4 | `print_netshaper_attrs` | C7 | the `"scope"` key's value is a string name on one branch and a number on the other; same for `"parent-scope"` | v7.2.0 |
| N5 | `print_netshaper_attrs` | C7 | the parent's id prints with the text `"id %u "`, indistinguishable from the handle's own id | v7.2.0 |
| N6 | `do_group` / `parse_leaves` | C9 | a second `leaves` word overwrites the first set without freeing it: the first leaves are silently dropped from the request and leaked | v7.2.0 |
| N7 | `do_cmd` / `do_group` | C9 | repeated `handle` or `parent` words silently overwrite; there is no `duparg` anywhere in the tool | v7.2.0 |

The two `ip xfrm` leads were leads, not findings, when this doc was written: they had had no checklist pass, only the two concrete faults a scan surfaced. The xfrm increment has since run that pass — both are findings, in [iproute2-xfrm-print-paths.md](iproute2-xfrm-print-paths.md).

## The findings

### N1. `usage()` says `get`; only `show` parses

`netshaper help` and every usage error print:

```c
/* netshaper/netshaper.c:34 */
		"COMMAND := { set | get | delete | group } dev DEVNAME\n"
```

But `main` dispatches four commands and `get` is not one of them:

```c
/* netshaper/netshaper.c:637-652 */
		if (strcmp(*argv, "set") == 0)
			return do_cmd(argc - 1, argv + 1, NET_SHAPER_CMD_SET);
		if (strcmp(*argv, "delete") == 0)
			return do_cmd(argc - 1, argv + 1, NET_SHAPER_CMD_DELETE);
		if (strcmp(*argv, "show") == 0)
			return do_cmd(argc - 1, argv + 1, NET_SHAPER_CMD_GET);
		if (strcmp(*argv, "group") == 0)
			return do_group(argc - 1, argv + 1);
		...
		fprintf(stderr,
			"Command \"%s\" is unknown, try \"netshaper help\".\n",
			*argv);
		exit(-1);
```

So `netshaper get dev eth0 handle scope netdev` answers `Command "get" is unknown, try "netshaper help".` — after help told the user to use `get`. The man page agrees with the parser, not the usage: `man/man8/netshaper.8:36` writes `netshaper { show | delete }`. Introduced by the tool's first commit (`6f7779ad`, whose usage at line 27 already said `get` and whose dispatch at line 257 already accepted only `show`), so every release since v6.18.0 has it. The fix is one word: `get` → `show` in `usage()`. A row needs only the binary: today the command is rc 255 and the message above; after the fix, the same line reaches the kernel.

### N2. There is no JSON mode, but the printers already pass keys

`main`'s option loop knows `-help`, `-Version`/`-V` and the color options; anything else is refused:

```c
/* netshaper/netshaper.c:619-623 */
		} else {
			fprintf(stderr,
				"Option \"%s\" is unknown, try \"netshaper help\".\n",
				opt);
			exit(-1);
		}
```

So `netshaper -j show …` exits 255 before any netlink — the tool does not silently ignore `-j` (the C5 shape elsewhere), it rejects it. Yet the print path is written *for* JSON: `print_netshaper_attrs` passes a key to every `print_*` call — `"dev"` (`:152`), `"scope"`/`"id"` (`:162-169`), `"parent-scope"`/`"parent-id"` (`:179-188`), and the bw/weight/metric fields after them — and there is no `new_json_obj` anywhere in the file, so those keys are dead weight today. Every sibling genl tool (vdpa, devlink, dcb) has JSON. The fix is a block: accept `-j`/`-p`, call `new_json_obj(json)` around `do_cmd`'s `NET_SHAPER_CMD_GET` reply and `delete_json_obj()` after — but it must decide N4's type first, or the JSON it gains will be wrong the day it matters.

### N3. `do_cmd` puts its error message on stdout

The two command paths print the *same* message on *different* streams:

```c
/* netshaper/netshaper.c:328 */
		printf("Kernel command failed: %d\n", err);
/* netshaper/netshaper.c:585 */
		fprintf(stderr, "Kernel command failed: %d\n", err);
```

`do_cmd`'s is a `printf`, so a kernel refusal lands on the data stream: piped or captured output gains a `Kernel command failed: -22` line. It is also redundant — `rtnl_talk` already printed the errno and the extack to stderr, because it calls `__rtnl_talk` with `show_rtnl_err` true (`lib/libnetlink.c:1203-1207`), so the user sees the real reason ("RTNETLINK answers: Invalid argument", bad-attribute pointers included) on stderr *and* a bare number on stdout. Introduced by `6f7779ad` (line 204 there); the stderr twin arrived with the group command. The fix is one line, either `fprintf(stderr, …)` to match `do_group`, or dropping the message and returning `err` with the library's diagnostics alone.

### N4. The `scope` key's value type varies

`print_netshaper_attrs` prints the scope as a name when it is in the table and as a number when it is not:

```c
/* netshaper/netshaper.c:161-165 */
			if (scope <= NET_SHAPER_SCOPE_MAX)
				print_string(PRINT_ANY, "scope", "scope %s ",
					     net_shaper_scope_names[scope]);
			else
				print_uint(PRINT_ANY, "scope", "scope %u ", scope);
```

and the same split for `"parent-scope"` (`:178-184`). A JSON reader that expects a string breaks the day the value is a number (or vice versa). The kernel's policy caps a request's scope at 3 (`[NET_SHAPER_A_HANDLE_SCOPE] = NLA_POLICY_MAX(NLA_U32, 3)`, `net/shaper/shaper_nl_gen.c:21`), and replies are kernel-generated, so the number branch is not reachable on a stock kernel today: it takes a crafted reply (EP2's crafted-blob row) or a future scope the old binary doesn't know — which is the point, since that is exactly when the type must stay stable. History: the first commit printed `net_shaper_scope_names[scope]` with no guard at all (an unbounded index, the shape the tc-aqm Q68 scan records as "already guarded"); `8c3177b1` fixed that by splitting into the two branches — choosing a type-varying key as the guard's shape.

**Decided (2026-12-06): always a string.** The unknown-scope branch formats the number as a decimal string and both branches go through `print_string`; N5's `"parent id %u "` lands in the same patch, since it touches the same lines. The reasons this is the choice that stands the test of time:

- **The type is not ABI yet, and that is the timing argument.** netshaper has no JSON mode (N2), so nothing consumes the key today. The first JSON-capable release makes the type ABI, and iproute2 has never changed a JSON key's type after the fact — it keeps even tipc's multi-word keys for compat. So the durable choice is the one that needs no future change, and it must land with or before the JSON mode, never after.
- **N4's text output is byte-for-byte unchanged.** `print_string` with `"7"` prints `scope 7 ` exactly as `print_uint` with `7` does, so nobody can observe the fix today — it only pins the JSON value type. A zero-visible-change patch is the safest there is, and the easiest for a maintainer to take.
- **It passes the evolution test.** When the kernel grows a scope, an old binary prints `"scope":"4"` and a new one `"scope":"group"` — both strings, so a 2026 schema (`"scope": string`) still validates years later. The alternatives do not: type-varying makes the schema unwritable; always-number discards the man-page-documented name for good; a second key (`scope-id`) makes every consumer check two places.
- **It is iproute2's own idiom for this case.** The rt_names `*_n2a` family — `rtnl_rtprot_n2a`, `rtnl_rtscope_n2a`, `rtnl_dsfield_n2a` (lib/rt_names.c:251, :386, :606) — returns a string always, formatting the number into the caller's buffer when there is no name, and that output (`ip route`, `ip rule`, `ip addr`) has carried `-j` for years.
- **Round-trip.** `parse_scope` accepts names only (netshaper.c:58-65), so the show output has to carry the name for anything pasteable back into `netshaper set`; `"scope":"netdev"` is, a number is not.

The patch (~12 lines), following the rt_names idiom:

```c
static const char *scope_name(__u32 scope, char *buf, int len)
{
	if (scope <= NET_SHAPER_SCOPE_MAX)
		return net_shaper_scope_names[scope];
	snprintf(buf, len, "%u", scope);
	return buf;
}

	/* both call sites, a small buffer beside them: */
	print_string(PRINT_ANY, "scope", "scope %s ",
		     scope_name(scope, b, sizeof(b)));
```

The sequencing rule: N4 (with N5) lands **before** N2's `new_json_obj`, so the first JSON netshaper ever emits already has the stable type. If N2 lands first, the fault is ABI from day one and this fix becomes a break.

### N5. The parent's id prints as a bare `id`

The parent block prints its id with the same text as the handle's own id:

```c
/* netshaper/netshaper.c:169 */
			print_uint(PRINT_ANY, "id", "id %u ", id);
/* netshaper/netshaper.c:188 */
			print_uint(PRINT_ANY, "parent-id", "id %u ", id);
```

The JSON keys are right (`"id"` and `"parent-id"`); the text is not. `handle scope node id 5 … parent scope netdev id 3` reads as though the node had two ids and the parent's were the node's — the two `id %u ` fields are indistinguishable, and the parent's loses its keyword exactly where the reader needs it. `parent scope %s` keeps its keyword (`:179-181`); the id should too: `"parent id %u "`. Since `8c3177b1`, which added the parent block. Cosmetic, but the fix is the same one-word shape as N1, and it belongs in the same patch as N2's JSON mode so text and JSON are decided together.

### N6. A second `leaves` word drops the first set and leaks it

`do_group`'s `leaves` branch re-parses into the same pointer:

```c
/* netshaper/netshaper.c:512-517 */
		} else if (strcmp(*argv, "leaves") == 0) {
			NEXT_ARG();
			num_leaves = parse_leaves(&argc, &argv, &leaves);
			if (num_leaves < 0)
				return -1;
			continue;
```

`parse_leaves` starts from its own NULL (`:394`) and writes `*leavesp = leaves` only on success (`:471-473`), so a second `leaves` word allocates a fresh set and overwrites `do_group`'s pointer: the first set is **silently dropped from the request** (only the last set is sent) and **leaked**. The failure path leaks too: `if (num_leaves < 0) return -1;` bypasses the `free_leaves` label (`:594`), and the second parse's error frees only its own allocation, so the first set is leaked there as well. Both are reachable from a single command line, with no diagnostic:

```
netshaper group dev eth0 handle scope node leaves scope queue id 1 weight 2 \
    leaves scope queue id 3 weight 4
```

sends only leaf 3. Since `e14b336a`. The fix is ip's own discipline: `duparg2("leaves", *argv)` before the branch (the tool has no `duparg` at all today), or free the old set first; a capture of the request bytes is the row that shows it.

### N7. Repeated `handle` or `parent` words silently overwrite

Neither command loop protects its keywords. `do_cmd`'s handle branch (`:240`) just re-parses:

```c
/* netshaper/netshaper.c:240-244 */
		if (strcmp(*argv, "handle") == 0) {
			handle_present = true;
			NEXT_ARG();
```

and `do_group`'s handle and parent branches (`:502-511`) do the same through `parse_scope_id`, which overwrites `handle_scope`/`handle_id` and `parent_scope`/`parent_id`. A repeated word is accepted, the last one wins, and nothing says so — `grep -c duparg netshaper/netshaper.c` is 0. The bw/weight keywords (`parse_shaper_arg`) share the fault. Less severe than N6 (nothing is dropped or leaked — the values are simply replaced), and the same class C9; the fix is the same `duparg2` on each keyword. Since `e14b336a` (do_cmd's `handle` since `6f7779ad`).

## The kernel side: checked, and clean

Two kernel leads suggested themselves while reading the tool and were **refuted** against `net/shaper/shaper.c` (7.4.0-rc4, `b6a9fa34ce41`); they are recorded here so nobody re-flags them.

- **No partial apply in the group doit.** The core is two-phase: `net_shaper_pre_insert` stores entries as "tentative" (`:403-405`: *"The mark will be set by net_shaper_commit() once the driver-side configuration succeeds"*), the device sees one batched call (`ops->group(binding, leaves_count, leaves, node, extack)`, `:1126`), `net_shaper_commit` publishes only after it succeeds (`:1136-1137`), and every failure path — per-leaf `pre_insert` included — reaches `rollback:` (`:1140-1142`), where `net_shaper_rollback` (`:447-460`) erases every non-valid entry. A partial apply would have to live inside a driver's `group()` callback, and the only in-tree implementer is netdevsim's stub `return 0` (`drivers/net/netdevsim/netdev.c:613-620`); iavf registers set/delete/capabilities and no `group` at all (`drivers/net/ethernet/intel/iavf/iavf_main.c:5180-5183`). This is unlike bridge's setlink (K25), where the flags commit before the refusing option.
- **The leaves are not unbounded.** The doit counts them first (`net_shaper_list_len`, `:78-87`, used at `:1282`), allocates exactly that many (`:1289`), and `net_shaper_parse_leaves` hard-checks the count (`WARN_ON_ONCE(i >= leaves_count)`, `:986`) while rejecting duplicates with an extack message (`:994-1004`). The count is bounded by the request's own message size, as any netlink attribute list is.

## The `ip xfrm` leads (X1, X2) — found by the xfrm increment

The largest print path with no write-up was `ip xfrm`; a scan surfaced two concrete faults. The xfrm print-path sweep then ran the full checklist over that code and replayed every claim through `ip xfrm monitor file`: both leads are findings now — X11 (no JSON) and X10 (the DELSA diagnostic) of [iproute2-xfrm-print-paths.md](iproute2-xfrm-print-paths.md), which carries twenty more, and the crafted corpus that increment checked into the repo pins them.

- **X1 (C5): the whole subsystem ignores `-j`.** There is no `new_json_obj` in `ip/xfrm_state.c`, `ip/xfrm_policy.c` or `ip/xfrm_monitor.c` (grep count 0 at `d7e038f9`); all printing is `fprintf`. `ip -j xfrm state show` prints plain text and exits 0, and so do policy and monitor. This is increment-scale work, not a patch: the print paths are text-only throughout, and running the checklist over them (as the tipc and bridge increments did) is the likely source of several more C3/C6/C10 findings.
- **X2 (C10): a DELSA diagnostic names the policy message.** The `XFRM_MSG_DELSA` short-attribute check says:

```c
/* ip/xfrm_state.c:1038 */
			fprintf(stderr, "Buggy XFRM_MSG_DELPOLICY: too short XFRMA_POLICY len\n");
```

inside the *state* path — copied from the policy path it was written for. Since `669ae748` (2005-11-07). One line.

## Prioritized: what to fix first

Ranked by value per line, with the recommended next step for each. Nothing below is sent until the user decides; every posting re-checks against `origin/main` first (today `d7e038f9`).

| Rank | Finding(s) | Why this order | Fix shape | What pins it |
|---|---|---|---|---|
| 1 | **N1** | misleads every new user on their first `netshaper help`; the man page contradicts the tool | one word in `usage()` (`get` → `show`) | the binary alone: rc 255 and the message today, a kernel round-trip after |
| 2 | **N3, X2** | error text on the data stream, and a diagnostic that names the wrong subsystem; both invisible until something fails | one line each (`printf` → `fprintf(stderr, …)`; `DELPOLICY` → `DELSA`/`XFRMA_SA`) | a refusal row (a bad handle) and a crafted short `XFRMA_SA`; source-read is enough to draft |
| 3 | **N6, N7** | silent request corruption: a second `leaves` word *sends less than was typed* with rc 0; repeated handle/parent/leaves keywords overwrite without a word | `duparg2` on `handle`, `parent`, `leaves` (and free the old set, or refuse the repeat) | a capture of the request bytes over a 7.4-rc guest (the family, not a driver); no live row possible until then |
| 4 | **N4 + N5, then N2** | JSON readiness, in order: the scope type is decided (always-string) and the fix is free only while no JSON mode exists — the first `-j` release would make the type ABI | N4+N5 as one small patch (N4 byte-neutral, N5's text change is the point), then `-j`/`-p` + `new_json_obj`/`delete_json_obj` around the GET print | crafted-reply rows (the genl-clones pattern) once a decoder exists; N1's row needs no kernel |
| 5 | **X1** | a whole subsystem without JSON is a project, not a patch | the xfrm increment: checklist pass over `xfrm_state.c`/`xfrm_policy.c`/`xfrm_monitor.c`, captures first, then the JSON port | the increment's own corpus, as tipc and bridge did |

Decisions, for the user:

- **N4's type — decided (2026-12-06): always a string**, the rationale and patch in N4. Decided now because it is free now: no JSON mode exists, so nothing breaks, and waiting until the first `-j` release would make the type ABI. Recorded, not sent — this doc is the preparation.
- **The shape of the send**: the one-liners (N1, N3, X2) as one "three small fixes" posting or three separate ones; the JSON series in its decided order (N4+N5, then N2); N6/N7 is one `duparg` series. Nothing is drafted for sending yet.
- **A netshaper corpus at all**: it needs a 7.4-rc workbench guest and a decoder, neither of which exists — that is a genl-clones increment decision, not this doc's.

## Negative results, so nobody rescans

- **C1, tree-wide**: every `rta_getattr_*`/`mnl_attr_get_*` call cross-checked against the kernel's `nla_policy` map (2,428 policies). Only false positives remain: `NLA_REJECT` entries (read-only attributes the kernel fills correctly but refuses on input) and the already-documented mptcp FAMILY. `RTA_EXPIRES` reads u64 in `ip/ipmroute.c:196` and that matches the ipmr fill (`nla_put_u64_64bit`, `net/ipv4/ipmr_base.c:278`); the IPv6 route policy's `NLA_U32` is input-only.
- **C7 trailing-space keys, tree-wide**: only the four already documented remain (P7 `q_fq`, P8 `iplink_can`, P9 `vdpa`).
- **Duplicate-key scan**: everything else is if/else branches or different objects (devlink); netshaper's N4 is the only genuine new one.
- **`ip l2tp` and `ip neigh` print paths**: presence-checked throughout, clean.

## What it means for goip

Nothing, yet: netshaper has no go port and no `pkg/xtcpnl` decoder (the genl-clones arc has devlink, vdpa, fou, mptcp and tipc). When one is written, parity includes the faults, as the P14 doctrine says — N1's rc 255 on `get`, N4's type-varying key, all of it — and this doc is where that increment's plan starts, exactly as [iproute2-vdpa-vstats-and-print-paths.md](iproute2-vdpa-vstats-and-print-paths.md) was for vdpa.
