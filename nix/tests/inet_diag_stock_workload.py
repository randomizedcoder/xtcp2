"""Run inside the NixOS test guest. Emit validated IPv4 dump samples as JSONL."""
import json
import subprocess


def run(*args):
    return subprocess.check_output(args, text=True)


def workload(cc, pairs):
    ns = f"diag-{cc}-{pairs}"
    prefix = ("ip", "netns", "exec", ns)
    run("ip", "netns", "add", ns)
    try:
        run("ip", "-n", ns, "link", "set", "lo", "up")
        assert run(*prefix, "sysctl", "-n", "net.ipv4.tcp_ehash_entries").strip() == "65536"
        run(*prefix, "sysctl", "-qw", f"net.ipv4.tcp_congestion_control={cc}")
        with subprocess.Popen([*prefix, "sockfill", "-pairs", str(pairs)],
                              stdout=subprocess.PIPE, text=True) as fill:
            try:
                if not fill.stdout.readline().startswith("SOCKFILL_READY"):
                    raise RuntimeError(f"{ns}: sockfill failed to establish {pairs} pairs")
                # Check a real connection's TCP_CONGESTION via ss's TCP_INFO display.
                sockets = run(*prefix, "ss", "-Htin4", "state", "established",
                              "sport", "=", ":2000")
                info = [line.split()[0] for line in sockets.splitlines() if line.startswith("\t")]
                if info != [cc] * pairs:
                    raise RuntimeError(f"{ns}: unexpected congestion algorithm or socket count")
                for state, mask, expected in (("established", 2, pairs * 2), ("listen", 1024, 1)):
                    label = f"{cc}-{pairs}pairs-{state}"
                    output = run(*prefix, "diag-bench", "--label", label, "--states", str(mask))
                    lines = output.splitlines()
                    assert len(lines) == 10
                    for i, line in enumerate(lines):
                        assert line.startswith("INET_DIAG_BENCH_SAMPLE ")
                        sample = json.loads(line.split(" ", 1)[1])
                        assert (sample["label"], sample["round"], sample["records"],
                                sample["global"]) == (label, i, expected, 0)
                        print(json.dumps(sample))
            finally:
                fill.terminate()
    finally:
        run("ip", "netns", "del", ns)


original = run("sysctl", "-n", "net.ipv4.tcp_child_ehash_entries").strip()
try:
    run("sysctl", "-qw", "net.ipv4.tcp_child_ehash_entries=65536")
    for algorithm in ("cubic", "bbr"):
        for connections in (2, 8192):
            workload(algorithm, connections)
finally:
    run("sysctl", "-qw", f"net.ipv4.tcp_child_ehash_entries={original}")
