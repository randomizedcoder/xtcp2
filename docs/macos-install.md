# Installing the macOS collector

`xtcp2-mac` reads `net.inet.tcp.pcblist_n`. On macOS 27 the kernel returns an
empty list to anyone but root, so the collector is split in two:

| Program | Runs as | Does |
|---|---|---|
| `xtcp2-macd` | root, under launchd | accepts a connection on a unix socket, checks who it is, reads the sysctl once, writes the bytes back |
| `xtcp2-mac` | an ordinary user (`-daemon`) | fetches those bytes, parses, maps to `XtcpFlatRecord`, ships |

The daemon does nothing else: no parsing, no configuration, no files, no
network. Design: [design-macos-tcp-collection.md](design-macos-tcp-collection.md),
section *Privilege separation*.

Pick **one** of the four ways to install it.

## 1. nix-darwin (a Nix-managed Mac)

In the nix-darwin flake:

```nix
{
  inputs.xtcp2.url = "github:randomizedcoder/xtcp2";

  darwinConfigurations."dave-m5" = nix-darwin.lib.darwinSystem {
    modules = [
      xtcp2.darwinModules.xtcp2-macd
      {
        services.xtcp2-macd.enable = true;
        services.xtcp2-macd.package = xtcp2.packages.${pkgs.system}.xtcp2-macd;
      }
    ];
  };
}
```

Then `darwin-rebuild switch --flake .#dave-m5`. `xtcp2-mac` itself comes from the same flake:
`packages.${system}.xtcp2-mac`. Options: `services.xtcp2-macd.{socket,
allowGroup, allowUid, logFile}` — see `nix/darwin-module.nix`.

## 2. Nix, without nix-darwin

```console
$ nix build .#xtcp2-macd-launchd .#xtcp2-macd .#xtcp2-mac
$ sudo mkdir -p /var/run && sudo cp result-1/Library/LaunchDaemons/*.plist /Library/LaunchDaemons/
$ sudo launchctl bootstrap system /Library/LaunchDaemons/com.randomizedcoder.xtcp2-macd.plist
$ ./result-2/bin/xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 -marshal summary
```

The job runs the daemon from the Nix store and waits for the volume to
mount at boot. To remove it:

```console
$ sudo launchctl bootout system/com.randomizedcoder.xtcp2-macd
$ sudo rm /Library/LaunchDaemons/com.randomizedcoder.xtcp2-macd.plist
```

Do not garbage-collect the store path while the job is installed; the
job's plist names it.

## 3. The installer package (no Nix, no Homebrew)

Built on a Mac with Nix:

```console
$ nix build .#xtcp2-macd-pkg
$ cp -L result /tmp/xtcp2-macd.pkg
$ sudo installer -pkg /tmp/xtcp2-macd.pkg -target /
```

Copy the package to `/tmp` before installing it. `result` is a symlink
into the Nix store, and when the checkout is in a protected folder such as
`~/Downloads` and you are logged in over SSH, `sudo installer` cannot read
the file there and reports the path as invalid. `cp -L` makes a real copy.

That installs `/Library/PrivilegedHelperTools/xtcp2-macd`,
`/usr/local/bin/xtcp2-mac`, and the launchd job, and starts the job. To
remove it:

```console
$ sudo launchctl bootout system/com.randomizedcoder.xtcp2-macd
$ sudo rm -r /Library/PrivilegedHelperTools/xtcp2-macd /Library/LaunchDaemons/com.randomizedcoder.xtcp2-macd.plist /usr/local/bin/xtcp2-mac
```

## 4. Homebrew

```console
$ brew install --build-from-source <checkout>/packaging/homebrew/Formula/xtcp2-macd.rb
$ sudo brew services start xtcp2-macd
```

`sudo` is required: Homebrew otherwise runs the service as the installing
user, and the kernel then hides the list from the daemon. To remove it:

```console
$ sudo brew services stop xtcp2-macd
$ brew uninstall xtcp2-macd
```

## Verifying

```console
$ ls -l /var/run/xtcp2-macd.sock
lrwxr-xr-x  1 root  admin  0 27 Nov 10:01 /var/run/xtcp2-macd.sock -> /private/var/run/xtcp2-macd.sock
$ xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 -marshal summary
$ tail /var/log/xtcp2-macd.log
```

Without `-daemon`, `xtcp2-mac` still reads the sysctl itself and needs
root (`sudo xtcp2-mac`), which is fine for testing.

## Records

`xtcp2-mac` prints the records the Linux `xtcp2` daemon produces, one row
per TCP socket, so Mac rows and Linux rows go into the same table
(`docs/design-macos-record-mapping.md`):

```console
$ xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 | head -1   # JSON lines, one record per row (the default)
$ xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 -marshal csv | head -3
$ xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 0 -marshal protobuflist -dest file:poll.pb
$ xtcp2-mac -daemon /var/run/xtcp2-macd.sock -count 1 -marshal socket   # each socket's kernel fields, as before
```

- Every record is stamped `platform = "darwin"` and `kernel_version` (the
  kernel's release), which is what tells the two collectors' rows apart.
- The cookie is a hash of the socket's kernel address, salted with the boot
  session UUID, so no kernel address reaches a record. `-cookie raw` writes
  the address itself; the log line at startup says which one is in use.
- `-capture FILE` keeps the raw reply in `FILE` and writes `FILE.meta.json`
  beside it, with the read time and the kernel clock. `-replay FILE` reads
  that sidecar to date the timer deadlines; without it
  `inet_diag_msg_expires` is 0 and the log says so. Both files name the host
  and the capture holds its addresses, so keep them out of git.

## Who may fetch

The socket is `root:admin`, mode `0660`. The daemon checks the caller's
credentials on the connection itself (`LOCAL_PEERCRED`: uid and every group
at connect time, not a later lookup of the name) and lets through:

- root, always;
- members of `admin` (macOS's administrator group) — change with
  `-allow-group <name>`, repeatable;
- any uid named with `-allow-uid <n>`, repeatable.

Anyone else is refused, and the refusal is logged with uid and pid. Every
fetch is logged too (uid, pid, bytes). Membership is an administrator
privilege: the PCB list shows every TCP connection on the host, including
other users'.

## When it does not work

| Symptom | Cause | Fix |
|---|---|---|
| `dial unix … connect: no such file or directory` | daemon not running | `sudo launchctl print system/com.randomizedcoder.xtcp2-macd`, read `/var/log/xtcp2-macd.log` |
| `… connect: permission denied` | not root, not in the access group | add the user to the group, or `-allow-uid`; the group list is read at login, so re-login after `dseditgroup` |
| `refused: caller uid … is not …` | connected, then rejected | same as above; the daemon is running |
| `xtcp2-macd is not running as root: only root is shown … (status 4)` | the job runs as the user | the Homebrew service must be started with `sudo`; launchd system-domain jobs run as root |
| `82 sockets (86 announced, 4 closed or not yet attached)` | normal | the kernel's count includes closed sockets it has not reaped yet; they are not sockets in use |
| `poll 1: the kernel returned an empty TCP PCB list … (kernel reports N PCBs)` | `-daemon` was not given and the collector is not root | run through the daemon, or with `sudo` for a test |
| `PCB list changed during read` repeated | should not happen | the kernel walks the list under one lock; if this appears the kernel changed — report it with the macOS version |

## Release checklist

- `nix build .#xtcp2-macd-pkg .#xtcp2-macd-launchd` on a Mac.
- Tag the release `vX.Y.Z`; the Homebrew formula's `url` carries the tag,
  and `brew audit` wants its `revision` (`git rev-parse vX.Y.Z^{commit}`).
- `nix flake check` on both systems; `checks.xtcp2-macd-pkg` and
  `checks.homebrew-formula` run on the Mac.
