# How xtcp2 collects TCP sockets from every network namespace today

Background for [One inet_diag dump for every namespace](inet-diag-all-netns.md). A `NETLINK_SOCK_DIAG` socket only ever reports the namespace it was created in, so a host-wide socket monitor has to keep its own copy of the kernel's set of network namespaces, and one socket inside each. This page lists the steps xtcp2 takes, then the problems in keeping that copy correct. Code is in `pkg/nsdiscover/` and `pkg/xtcp/ns_*.go`.

The hard part is not the dump. It is that the set of namespaces changes underneath the monitor, nothing reports the changes, and most of the handles userspace is given name something other than the namespace. A monitor that gets this wrong does not fail: it reports the wrong sockets, or misses some, with no error.

## The steps

Steps 1 to 4 run before every poll, steps 5 to 7 once per new namespace, and steps 8 and 9 on every poll. Steps 1 to 3 are the path on kernels without `listns(2)` (Linux < 6.19); [the next section](#with-listns2-linux--619) says what `listns()` changes.

1. **Scan `/proc` for namespaces that have a process.** xtcp2 walks `/proc` with `getdents64()` and calls `readlinkat()` on every `<pid>/ns/net`, parsing the inode out of `net:[<inum>]`. This costs O(processes) rather than O(namespaces), is gated by `ptrace_may_access()` (so it needs `CAP_SYS_PTRACE` even as root, and silently finds only its own namespace without it), and needs the host's pid namespace.

2. **Scan bind mounts for namespaces that have no process.** It `stat()`s every file in `/run/netns` and `/run/docker/netns` to find nsfs bind mounts. These directories are conventions of iproute2 and Docker rather than kernel interfaces, and a monitor in a container sees new mounts only if its own mount of the directory is `rslave` or `rshared`. A namespace kept alive only by an open fd or a socket appears in neither scan.

3. **Merge the two scans by inode.** Namespaces are keyed by `ns.inum`, and the `/proc` entry wins when both scans find the same one. xtcp2 skips its own pid in step 1: `/proc/<pid>/ns/net` is the thread-group leader's namespace, and if one of the threads from step 5 is the leader, that namespace looks populated forever.

4. **Work out what was created and what has gone.** Nothing notifies of creation or destruction (`RTM_NEWNSID` covers only namespaces that have an nsid in the listener's namespace), so a namespace is new when a scan first reports it and gone when a complete scan no longer does. Caps on namespaces tracked, namespaces per cgroup owner, adds per scan and scan time stop a tenant that creates namespaces quickly from exhausting the monitor.

5. **Pin an OS thread for each new namespace.** `setns()` changes only the calling thread, and Go multiplexes goroutines over threads, so the goroutine is pinned with `runtime.LockOSThread()` and the thread's original namespace is saved from `/proc/thread-self/ns/net`.

6. **Enter the namespace.** The thread opens `/proc/<pid>/ns/net` or the bind-mount path and calls `setns(fd, CLONE_NEWNET)`, which needs `CAP_SYS_ADMIN` and is retried with backoff. The handle names a pid or a path rather than a namespace, so the thread then `fstat()`s the fd and compares the inode with the one from step 1. If the open, the `setns()` or the comparison fails, step 7 must not run, and the namespace goes uncollected.

7. **Open the socket inside it.** `socket(AF_NETLINK, SOCK_DGRAM, NETLINK_SOCK_DIAG)` and `bind()`; being in the namespace at `socket()` time is the only way to get a socket that reports it. The thread and the socket each hold a reference on the `struct net`, so the monitor itself keeps a dead namespace alive until the next scan.

8. **Dump every namespace, every poll.** xtcp2 sends two `SOCK_DIAG_BY_FAMILY` dump requests (`AF_INET`, then `AF_INET6`) on every one of those sockets, with one receiver per socket waiting for each `NLMSG_DONE`. Each dump walks the shared `tcp_hashinfo` and skips other namespaces' sockets one by one, so N namespaces cost N walks of the host's whole table.

9. **Tag each record with its namespace.** The records carry no namespace identity, so each is tagged in userspace with the inode of the namespace whose socket it arrived on.

10. **Leave the namespace when it goes.** The socket is closed and the thread's original namespace restored. If the restore fails the thread has to be destroyed rather than returned to the scheduler, or unrelated code later runs in a tenant's namespace.

The result is one thread, one socket and two O(host sockets) dumps per namespace per poll, plus a `/proc` scan per poll, and coverage that is only as good as the discovery in steps 1 and 2.

## With `listns(2)` (Linux ≥ 6.19)

xtcp2 lists namespaces with `listns(2)` and opens them with `open_by_handle_at(FD_NSFS_ROOT)`. This is a large improvement to steps 1 to 3 and to step 6:

- A listing is O(namespaces): 12 µs for 100 namespaces on a host with 3000 processes, where the `/proc` scan takes 7 ms (Linux 7.3.1 guest).
- The namespace id is never reused, so a handle built from it names the namespace itself. Entry by id has no pid race.
- Namespaces held only by an open fd become visible.

It does not remove the steps, and it adds two constraints of its own:

- **The `/proc` scan still runs whenever a new namespace appears.** The per-tenant quota needs each new namespace's cgroup, and only a process gives one. In steady state there is no scan.
- **A thread inside a namespace keeps it in the list.** The thread of step 5 has to leave as soon as the socket is open, or xtcp2 never sees the namespace die. (The socket alone does not keep it listed.)

Steps 5 to 10 remain: one `setns()`, one socket and one walk of the shared table per namespace.

## What makes this hard

Each item below is a way a monitor ends up with a copy that disagrees with the kernel. The "found" notes are defects xtcp2 itself had; all were silent.

### 1. Nothing reports a change, so the copy is always a little old

There is no notification of a network namespace being created or destroyed, with or without `listns()`. The monitor relists before every poll and compares.

- A namespace created and destroyed between two polls is never seen.
- A namespace's sockets are missed until the poll after it is first listed.
- The cost of staying current is paid on every poll, whether or not anything changed. Before `listns()` that cost grows with the number of processes on the host, not with the number of namespaces.

A `/proc` scan is also not a snapshot. A namespace whose only process is replaced during the walk can be missed by a scan that otherwise completed, and is then deleted and added again one poll later.

### 2. Most handles do not name the namespace

| Handle | What it really names | Failure |
|---|---|---|
| `/proc/<pid>/ns/net` | whatever process has that pid when it is opened | the pid exits and is reused between scan and open |
| bind-mount path | whatever is mounted there when it is opened | the mount is replaced |
| inode number (`ns.inum`) | a namespace, until it is freed | reused at once: namespaces created one after another got the same number (measured, 7.3.5) |
| namespace id (`listns`) | the namespace | none, but ≥ 6.19 only |

So on the `/proc` path every open has to be followed by an `fstat()` and a comparison (step 6), and even that only proves the fd has the expected inode number, not that it is the same namespace that was scanned.

The inode is also what the monitor's output is keyed by, because it is what every other tool shows (`/proc/<pid>/ns/net`, `lsns`, `ip netns identify`). Two namespaces that existed at different times can therefore share a key in stored data. With `listns()` xtcp2 can at least detect the reuse (same inode, different id) and restart tracking; without it, it cannot tell, and goes on polling the old namespace's socket.

*Found:* the open was not checked against the scan until this review.

### 3. A partial view looks the same as a small host

Both discovery methods return a short answer, with no error, to a caller that is not allowed to see everything:

- The `/proc` scan without `CAP_SYS_PTRACE` finds only the caller's own namespace.
- `listns()` without `CAP_SYS_ADMIN`, or from a user namespace other than the initial one, lists only the namespaces the caller is in (measured, 7.3.5).

A monitor that trusts a short answer deletes every namespace it was tracking. xtcp2 checks the capability and the user namespace before using `listns()`, and requires every listing to contain its own namespace. That last check is weak: it proves the listing is not empty, not that it is complete. There is no way for userspace to ask "is this everything?".

### 4. An incomplete answer must never delete

Scans are bounded by a deadline and by caps, because a tenant controls how many processes and namespaces exist. A bounded scan can stop early. "Not in this scan" then means "gone" only if the scan finished, and each early-stop path has to be handled separately.

*Found:* one path was wrong. A listing that hit its cap could delete a live namespace that had been admitted by the fallback scan.

### 5. The monitor changes what it observes

- **Its threads look like tenants.** Under the `/proc` scan, a monitor thread parked in a namespace makes that namespace look populated (step 3). Under `listns()`, it keeps the namespace listed after its last real holder has gone.
- **Its sockets pin memory.** A netlink socket created in a namespace holds the `struct net` after everything else has gone. It does not keep the namespace listed (measured), so the monitor finds out at the next listing, but until then a host with container churn carries dead namespaces on the monitor's account.
- **Its listeners cannot leave.** A socket that must be read from inside the namespace keeps a thread there, which defeats the `listns()` path entirely. With such listeners on, xtcp2 uses the `/proc` scan.

### 6. A socket's namespace is whatever the thread happens to be in

The namespace of a diag socket is not an argument to `socket()`; it is the calling thread's namespace at that moment. If entry failed and the code carries on, the socket opens in the host namespace and works perfectly, and the host's sockets are recorded under a tenant's label.

*Found:* exactly this, on a failed `open()` and on a failed `setns()` (xtcp2 #386): thousands of host records per poll under a tenant's name. Every failed step now has to stop before the socket is opened.

The reverse also happens. If restoring the thread's namespace fails in step 10 and the thread goes back to the pool, unrelated code runs in a tenant's namespace. The only safe response is to destroy the thread. *Found:* an earlier version leaked these threads under container churn until the process died at its 2000-thread limit.

### 7. Finding a namespace does not say whose it is

A tenant with a user namespace can create network namespaces as fast as it likes, so a monitor needs a per-tenant limit. The owner comes from a process's cgroup, which means:

- `listns()` alone gives ids with no owner, so the O(processes) scan comes back for every new namespace.
- A tenant that sits at its limit, with one more namespace always waiting, makes every poll run the full scan. Remembering "already scanned" would be a cache keyed on input the tenant controls.
- A namespace held only by an open fd has no process and so no owner. A tenant can create these without limit (a thread unshares, opens its namespace, and goes back).

*Found:* such namespaces were first treated like host bind mounts and exempted from the limit, so one tenant could fill the monitor's table. They now share a single owner.

### 8. Very little can be cached

The efficiency argument pushes toward caching; almost nothing is safe to cache. xtcp2 caches one thing: namespace id → inode, which cannot change during the namespace's life, and prunes it only after a listing that finished. Everything else (the set itself, pids, paths) is read again before every poll. A namespace's name and owner are read once, when it is admitted, and are wrong if its process had not yet reached its final cgroup.

## What a single dump would remove

| Problem | With one all-namespace dump from `init_net` |
|---|---|
| 1. stale copy, missed short-lived namespaces | no copy: each dump sees the sockets that exist |
| 2. handles that do not name the namespace | nothing is opened |
| 3. partial view | one permission check, with an error |
| 4. incomplete scans deleting | nothing to delete |
| 5. observer effect | no threads or sockets in other namespaces |
| 6. socket in the wrong namespace, mislabelled records | the kernel tags each record |
| 7. owner lookup | still needed for names and owners, but a failure there costs a label, not coverage |
| 8. caching | only tag → name, which is cosmetic |

It also replaces N walks of the shared table with one. Discovery would remain for naming, where being late or wrong loses a label rather than sockets.

A reusable tag would carry problem 2 into the data, which is why the proposal tags records with the namespace cookie and not the inode: see [Namespace identity in every record](inet-diag-all-netns.md#namespace-identity-in-every-record).
