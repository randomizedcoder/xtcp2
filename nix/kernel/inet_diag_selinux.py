"""Verify that enforcing tcpdiag policy gates a host-wide request."""
import errno
from pathlib import Path
import runpy
import sys


def main():
    policies = Path(sys.argv[1])
    probe = runpy.run_path(sys.argv[2])
    selinux = Path("/sys/fs/selinux")
    local, host_wide = probe["LOCAL"], probe["GLOBAL"]
    for policy, description, command, expected in (
        ("allow", "authorized host reader", host_wide, 0),
        ("deny", "same host reader without nlmsg_read", host_wide, errno.EACCES),
        ("allow", "read permission restored", host_wide, 0),
        # netlink_xperm: the policy names message types one by one.
        ("xperm", "per-type policy admits the local dump", local, 0),
        ("xperm", "per-type policy denies the host-wide dump", host_wide, errno.EACCES),
    ):
        (selinux / "load").write_bytes((policies / policy).read_bytes())
        if (selinux / "enforce").read_text().strip() != "1":
            raise RuntimeError("SELinux must be enforcing")
        # Early init uses the initial kernel SID. Give the userspace socket
        # its own type so sock_has_perm() applies the tcpdiag class policy.
        Path("/proc/self/attr/sockcreate").write_bytes(b"user_u:object_r:diag_t")
        probe["expect"](description, probe["dump_errno"](command), expected)
    print("INET_DIAG_SELINUX_PASS")


if __name__ == "__main__":
    main()
