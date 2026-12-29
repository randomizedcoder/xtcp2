# iproute2: `ip netns set` and `list-id` (RS)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W1 (`docs/netlink/coverage-status.md`, "Workbench breadth").

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipnetns.c, lib/namespace.c). **Seen live:** workbench
kernel 7.3.1, ip 7.2.0.

**Setup:** each peer is an unnamed namespace held by `unshare -n sleep`, named by its pid. ip's `netns set`
accepts a pid; it refuses a `/proc/PID/ns/net` path with `Invalid netns name`, rc 255.

### RS1: a negative `nsid` names the wrong word

- **Site:** ipnetns.c:415,425. The `>= 0` check passes `argv[1]` to `invarg`, which is past the end.
- **Trigger:** `ip netns list-id nsid -1`.
- **Outcome:** `Error: argument "(null)" is wrong: "nsid" value should be >= 0`, rc 255. By contrast,
  `ip netns set PID -1` names `"-1"` correctly.
- **Pinning row:** `nsid/err-list-nsid-neg`.
- **goip:** matches ip's bytes (parity).
- **Status:** confirmed.

### RS4: `set` with a missing pid fails silently, and trailing words are ignored

- **Site:** ipnetns.c:986-1008; lib/namespace.c:123,221.
- **Trigger:** `ip netns set 999999 3`; with a fresh peer, `ip netns set PID 1 junk`.
- **Outcome:** the first is rc 1 with nothing on stdout or stderr. The second is rc 0, nsid 1 is assigned, and
  `junk` is ignored.
- **Pinning rows:** `nsid/err-set-nopid`, `nsid/set-junk`.
- **goip:** matches ip.
- **Status:** confirmed.

### RS5: exit codes vary by path

- **Outcome:** a kernel refusal of `set` is rc 2; a bad nsid word is rc 255; `set` with no name is rc 1 (`No
  netns name specified`); `set NAME` with no nsid is rc 1 (`No nsid specified`); a `list-id target-nsid` the
  kernel refuses is rc 1 after `Dump terminated`; a `list-id nsid` the kernel refuses is rc 2.
- **Pinning rows:** the `nsid/err-*` rows each pin their rc.
- **Status:** confirmed (a consistency note).

### RS6: JSON drops `current-nsid` when it is unassigned

- **Site:** ipnetns.c:308.
- **Trigger:** peer 7 assigns this namespace nsid 4 (`nsenter -t PID -n ip netns set $$ 4`), then
  `ip -j netns list-id target-nsid 7`.
- **Outcome:** text prints `nsid 4 current-nsid unassigned`; JSON prints `[{"nsid":4}]`.
- **Pinning rows:** `nsid/list-target`, `nsid/json-list-target`.
- **goip:** matches ip's bytes.
- **Status:** confirmed. Cross-referenced from `iproute2-print-json-bugs.md`.

### RS2: the target-nsid name cache (lead, not pinned)

- **Lead:** ipnetns.c:324-329 looks a peer's name up with the wrong netns id on a cache miss, and caches the
  result.
- **Why not pinned:** it needs a named peer. The workbench's capture step runs under `ip netns exec`, whose
  private mount namespace hides any name a pre step adds, and the rows' own names are shared between parallel
  rows.
- **Status:** lead. A unit test with a crafted dump settles it.

### RS3: a 255-character name overflows a stack buffer

- **Site:** ipnetns.c:275 `print_nsid` has `char name[NAME_MAX]`, 255 bytes; `netns_get_name` (:259) copies a name
  into it with `strcpy`, 256 bytes for the longest name a directory can hold.
- **Trigger:** the copy needs a miss in the name cache, which a second `list-id` in one batch gives, because the
  first took the name out: `ip netns add N; ip netns set N 9; printf 'netns list-id\nnetns list-id\n' | ip -batch -`
  with N 255 characters long.
- **Outcome:** `*** buffer overflow detected ***: terminated` and SIGABRT in a fortified build; without
  `_FORTIFY_SOURCE`, one NUL byte past the array. A name of 254 fits.
- **Impact:** small. Making the name takes root, and the byte written is always 0.
- **goip:** prints the name.
- **Status:** confirmed 2026-12-27, ip 7.3.0 (goip W21); a lead since W1. Still present at `dd6815bf`.
