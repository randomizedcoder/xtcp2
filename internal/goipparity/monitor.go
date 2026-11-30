//go:build goip_write

package goipparity

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// The monitor rows' comparison — the EG1 row kind (docs/netlink/
// goip-parity-events.md, EG1-T01). A monitor row is the inverse of a dump
// row: the notification is the point, so the driver records no pcap and
// applies no datagram floor — the until-EREs are the row's own floor, the
// helper's own rc — and this reads the three sides' stdout through the same
// facet machinery the dumps' stdout half uses, after collapsing the one
// noise class that machinery cannot see for itself.
//
// # The three noise classes (V391's measurements)
//
//  1. The canary retry's blocks. The helper joins 224.0.0.250 on the
//     canary device until the monitor prints it, deleting and rejoining
//     while it does not, and whichever side the race hits prints the extra
//     Deleted blocks — four stanza shapes, isCanaryStanza's, from the mcast
//     stanza to the IGMP neighbor the join solicits. The retry count is the
//     race itself, so it cannot be a finding: collapseCanary drops every
//     Deleted canary block and keeps the join run the helper's loop broke
//     on — the readiness signal, whose rendered text IS compared.
//  2. The random veth MAC and its derived addresses. Not this file's
//     problem, and deliberately so: the rows' Setup pins the veth MACs (the
//     corpus's own device rule, the addr corpus's 02:00:00:00:d0:00 dummy),
//     so the MAC facet and the solicited-node multicast line are comparable
//     as they stand. A goip that prints a MAC the row did not pin is a
//     finding, which is the point of pinning.
//  3. The carrier transient. The trigger's `down; up` settles
//     asynchronously, so the first stanza after the up prints `state
//     LOWERLAYERDOWN` with `NO-CARRIER` when the carrier had not returned and
//     `state UP` when it had. That is D_control: when the two reference
//     captures catch each shape, the state finding is in the control and
//     SubtractStdout removes it. When the controls agree and goip caught the
//     other shape, the finding stands — the plan's own boundary, "the goip
//     row's shape is accepted while it lies inside the controls' own
//     disagreement" — and the row goes to the findings rule rather than to a
//     suppression, because state is a Value-class keyword and a suppression
//     would also hide the real state render bug the corpus exists to catch.
//
// # The floor, which is not a datagram count
//
// The helper exits 1 when the canary never printed or an until-ERE never
// matched, and that rc is the row's floor. But it also exits 1 when the
// trigger itself failed — the refusal rows, whose expect is the helper's own
// rc on every side — so the rc's value cannot be the rule. Two are, both
// read here:
//
//   - the helper's own complaint, on any side: `xtcp2-nl-ipmon: …` on
//     stderr is a canary that never printed or an ERE that never matched,
//     and the row is a FAIL naming it. The trigger's own stderr is not the
//     helper's complaint and lands in the same .err unflagged.
//   - the three sides' rc must agree, whatever the value: the kernel
//     refusing goip's trigger but not `ip`'s, or the reverse, is a real
//     divergence even when both stdouts are only canary blocks.

// canaryAddrCst is the helper's canary (netlink-capture.nix's ipmon): the
// group whose join makes the monitor's subscription observable. Named here so
// collapseCanary and the helper cannot drift apart silently.
const canaryAddrCst = "224.0.0.250"

// igmpReportCst is the IGMPv3 membership-report group (RFC 3376): the
// canary's autojoin solicits a report on it and the kernel keeps a NOARP
// neighbor for the report on the canary device, whose deletion the retry
// prints — the V398 live gate's capture: `Deleted 224.0.0.22 dev c0
// lladdr 01:00:5e:00:00:16 NOARP` (01:00:5e:00:00:16 is the group's own
// MAC). Named beside canaryAddrCst for the same reason: the helper's
// canary and the collapse must not drift apart silently.
const igmpReportCst = "224.0.0.22"

// monitorComplaintCst is the prefix the helper puts on its own complaints
// (the canary that never printed, an until-ERE that never matched), which is
// the floor the plan gives the row. A trigger's own failure is not the
// helper's complaint, which is what makes the refusal rows legal.
const monitorComplaintCst = "xtcp2-nl-ipmon: "

// ErrMonitorFloor is a monitor row whose helper complained on stderr: the
// canary never printed, or an until-ERE never matched.
var ErrMonitorFloor = fmt.Errorf("goipparity: monitor row floor")

// ErrMonitorSide is a monitor row whose three sides' helper rc disagree.
var ErrMonitorSide = fmt.Errorf("goiparity: monitor row exit status")

// ErrMonitorExit is a monitor row whose three sides agree on an rc that is
// not the row's declared MonitorExpectRC.
var ErrMonitorExit = fmt.Errorf("goipparity: monitor row unexpected exit status")

// ErrMonfileSide is a monfile row whose three sides' replay rc disagree.
var ErrMonfileSide = fmt.Errorf("goipparity: monfile row exit status")

// ErrMonfileExit is a monfile row whose three sides agree on an rc that is
// not the row's declared one — the replay's own, the tools' decoder's.
var ErrMonfileExit = fmt.Errorf("goipparity: monfile row unexpected exit status")

// ErrMonfileStderr is a monfile row whose stderr broke the rc rule: a side
// that complained on a clean replay, or a refusal side that did not.
var ErrMonfileStderr = fmt.Errorf("goipparity: monfile row stderr")

// ErrMonfileGolden is a monfile row whose side did not print the committed
// record it is held to — the measurement of record, T03's hermetic twin.
var ErrMonfileGolden = fmt.Errorf("goipparity: monfile row golden")

// FacetMcastGroups is a monitor row's multicast group events: one element
// per `inet mcast` or `inet6 mcast` stanza (print_addrinfo), as
// `[Deleted ]IFINDEX: DEV FAMILY GROUP`. The dump facets do not see the
// group — it carries no /prefix and `mcast` is not a keyword — so the
// monitor comparison adds this one. It is DivergencePresence: a wrong group
// is not allowlistable.
const FacetMcastGroups StdoutFacet = "mcastgroups"

// reMcastStanza is a multicast stanza line: the optional Deleted, the
// ifindex, the device, the family and the group.
var reMcastStanza = regexp.MustCompile(`^(Deleted )?(\d+): (\S+)\s+(inet6?) mcast (\S+)`)

// mcastGroups is the FacetMcastGroups multiset of one monitor's output.
func mcastGroups(s string) multiset {
	m := multiset{}
	for _, line := range splitLines(s) {
		if g := reMcastStanza.FindStringSubmatch(line); g != nil {
			m.add(g[1] + g[2] + ": " + g[3] + " " + g[4] + " " + g[5])
		}
	}
	return m
}

// diffMcast is the FacetMcastGroups finding between two outputs, or nil.
func diffMcast(command, ref, sub string) []StdoutDivergence {
	r, s := mcastGroups(ref).diff(mcastGroups(sub))
	if r == "" && s == "" {
		return nil
	}
	return []StdoutDivergence{{
		Command: command, Facet: FacetMcastGroups,
		Class: nlparity.DivergencePresence, Ref: r, Sub: s,
	}}
}

// collapseCanary drops the canary retry's blocks and keeps the join the
// helper's loop broke on.
//
// A block is a stanza line — column zero, `N: …` or `Deleted N: …`, with
// or without ipmonitor's `all` banner — plus the indented lines that
// follow it, which is how the monitor's own output is shaped. A canary
// block is one whose stanza line is a canary stanza (isCanaryStanza's
// four shapes). The helper joins the canary, waits one second for the
// monitor to print it, and deletes and rejoins it when it has not, so
// every Deleted canary block is a retry's and what the loop broke on is
// the last run of canary blocks no delete follows: the readiness join's
// own run, one block per stanza shape the row's monitor subscribes to
// (the link rows' `mcast` alone, the addr rows' `mcast` and `/32`, the all
// rows' route and neighbor with them). The shapes the race prints are
// that run alone (a monitor subscribed in time, V391's no-retry run) and
// the Deleted blocks before it (the retry — V398's capture: the goip side
// saw the delete, the two ip sides did not). The Deleted twins go, not the
// join: the join's own rendered text is the comparison's to make, and a
// goip that printed the canary block differently must be a finding.
func collapseCanary(text, canaryDev string) string {
	lines := strings.Split(text, "\n")

	// A stanza line opens a block at column zero; the indented lines
	// that follow it are the block's. A leading continuation line or a
	// blank line is a block of its own, kept as it stands.
	type block struct {
		start, end int
		canary     bool
		deleted    bool
	}
	blocks := make([]block, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		if i > 0 && isContinuation(lines[i]) {
			continue
		}
		end := i + 1
		for end < len(lines) && isContinuation(lines[end]) {
			end++
		}
		blocks = append(blocks, block{
			start: i, end: end,
			canary:  isCanaryStanza(lines[i], canaryDev),
			deleted: isDeletedStanza(lines[i]),
		})
		i = end - 1
	}

	// The readiness join: the last canary block the retry did not delete,
	// and the run of consecutive undeleted canary blocks ending there.
	last := -1
	for b := range blocks {
		if blocks[b].canary && !blocks[b].deleted {
			last = b
		}
	}
	keepFrom := 0
	if last >= 0 {
		keepFrom = last
		for keepFrom > 0 && blocks[keepFrom-1].canary &&
			!blocks[keepFrom-1].deleted {
			keepFrom--
		}
	}

	out := make([]string, 0, len(lines))
	for b := range blocks {
		if blocks[b].canary && (b < keepFrom || b > last) {
			continue
		}
		out = append(out, lines[blocks[b].start:blocks[b].end]...)
	}
	return strings.Join(out, "\n")
}

// isCanaryStanza reports whether the line is a canary block's stanza line.
// The canary is the helper's own 224.0.0.250 autojoin on the canary device
// (netlink-capture.nix's ipmon), and its events print four stanza shapes:
// the `mcast` stanza the autojoin's RTM_NEWMULTICAST prints (print_addrinfo's,
// both families), the `inet ADDR/32 … autojoin` stanza its RTM_NEWADDR
// prints, the local route the address brings, and the NOARP neighbor on
// the IGMPv3 report group (igmpReportCst) on the canary device. A stanza
// opens at column zero, which is what tells the join's own line apart from
// a continuation line that happened to name the address.
func isCanaryStanza(line, canaryDev string) bool {
	if isContinuation(line) {
		return false
	}
	return strings.Contains(line, " "+canaryAddrCst+" ") ||
		strings.Contains(line, " "+canaryAddrCst+"/") ||
		strings.Contains(line, " "+igmpReportCst+" dev "+canaryDev+" ")
}

// isDeletedStanza reports whether the line is a delete event's stanza
// line: ipmonitor prints `Deleted ` before the stanza, after any `all`
// banner the row's monitor prefixed it with.
func isDeletedStanza(line string) bool {
	if strings.HasPrefix(line, "[") {
		if i := strings.IndexByte(line, ']'); i >= 0 {
			line = line[i+1:]
		}
	}
	return strings.HasPrefix(line, "Deleted ")
}

// isContinuation reports whether the line belongs to the stanza above it: a
// stanza opens at column zero and its lines are indented, which is the
// monitor's own format.
func isContinuation(line string) bool {
	return line != "" && (line[0] == ' ' || line[0] == '\t')
}

// CompareMonitorWithControl is the monitor rows' stdout comparison: the
// canary retry collapsed on each side, then the dumps' own comparison — the
// facets, D_control, the allowlist — unchanged. canaryDev is the row's
// canary device, the canary stanza's own anchor (the IGMP neighbor's).
func CompareMonitorWithControl(
	command, canaryDev, ipA, goip, ipB string, al *nlparity.Allowlist,
) StdoutReport {
	a := collapseCanary(ipA, canaryDev)
	g := collapseCanary(goip, canaryDev)
	b := collapseCanary(ipB, canaryDev)
	r := CompareStdoutWithControl(command, a, g, b, al)
	// The multicast groups, under the same D_control subtraction; the
	// finding is Presence, which the allowlist refuses to suppress.
	control := diffMcast(command, a, b)
	r.ControlSize += len(control)
	test := diffMcast(command, a, g)
	kept := SubtractStdout(test, control)
	if len(kept) != len(test) {
		r.ControlSuppressed = append(r.ControlSuppressed, test...)
	}
	r.Findings = append(r.Findings, kept...)
	return r
}

// compareMonitorRow is one monitor row's whole comparison: the floor, then
// the stdout. The netlink half is zero by construction — there is no pcap to
// parse — and the status is decided exactly as a read row decides it.
func compareMonitorRow(dir string, c Command, al *nlparity.Allowlist) Result {
	r := Result{Command: c, Status: StatusPass, MonitorRC: ""}

	rc := map[string]string{}
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.RCName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.RCName(side), err)
			return r
		}
		rc[side] = strings.TrimSpace(string(b))
	}
	r.MonitorRC = rc[SideGoip]

	// The floor: the helper's own complaint, on any side. Read line by line
	// rather than as a prefix so the report names the complaint itself,
	// which is what the operator needs to know.
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.ErrName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.ErrName(side), err)
			return r
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, monitorComplaintCst) {
				r.Status = StatusFail
				r.Err = fmt.Errorf("%w: %s: %s", ErrMonitorFloor, side, line)
				return r
			}
		}
	}

	// The refusal rows' own rule: the helper's rc is the row's expect
	// (MonitorExpectRC), so the sides must agree and then equal it. A kernel that refused one tool's trigger and not the other's is
	// a divergence no stdout comparison would name — both stdouts would be
	// canary blocks alone.
	if rc[SideIPA] != rc[SideGoip] || rc[SideIPA] != rc[SideIPB] {
		r.Status = StatusFail
		r.Err = fmt.Errorf("%w: ip_a=%s goip=%s ip_b=%s",
			ErrMonitorSide, rc[SideIPA], rc[SideGoip], rc[SideIPB])
		return r
	}
	if want := strconv.Itoa(c.MonitorExpectRC); rc[SideIPA] != want {
		r.Status = StatusFail
		r.Err = fmt.Errorf("%w: rc %s on every side, want %s",
			ErrMonitorExit, rc[SideIPA], want)
		return r
	}

	texts := map[string]string{}
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.StdoutName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.StdoutName(side), err)
			return r
		}
		texts[side] = string(b)
	}
	r.Stdout = CompareMonitorWithControl(
		c.Name, c.Canary, texts[SideIPA], texts[SideGoip],
		texts[SideIPB], al)

	gated := al != nil && al.IsGated(c.Name)
	switch {
	case gated && r.Stdout.Failed():
		r.Status = StatusFail
	case len(r.Stdout.Findings) != 0:
		r.Status = StatusWarn
	}
	return r
}

// The golden release suffixes, the committed records' own naming.
const (
	ip730Cst = "ip730"
	ip720Cst = "ip720"
)

// compareMonfileRow is one monfile row's whole comparison: the replay's own
// rc, the stderr rule, then the stdout — held to the committed records when
// Golden names a stem (the ip sides the .ip730 one, the goip side the one
// its Knob names), compared three-side when it does not. The netlink half is
// zero by construction, as a monitor row's is, and there is no canary to
// collapse and no control to subtract: the blob's bytes are the row's whole
// input, so the three renders cannot legitimately differ.
func compareMonfileRow(dir string, c Command, al *nlparity.Allowlist) Result {
	r := Result{Command: c, Status: StatusPass, MonitorRC: ""}

	rc := map[string]string{}
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.RCName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.RCName(side), err)
			return r
		}
		rc[side] = strings.TrimSpace(string(b))
	}
	r.MonitorRC = rc[SideGoip]

	// The rc rule, the monitor row's own: the sides must agree and then
	// equal the declared one, so a replay that was killed (rc 2, 126, 127,
	// 137) cannot pass as three agreeing empty outputs.
	if rc[SideIPA] != rc[SideGoip] || rc[SideIPA] != rc[SideIPB] {
		r.Status = StatusFail
		r.Err = fmt.Errorf("%w: ip_a=%s goip=%s ip_b=%s",
			ErrMonfileSide, rc[SideIPA], rc[SideGoip], rc[SideIPB])
		return r
	}
	if want := strconv.Itoa(c.MonitorExpectRC); rc[SideIPA] != want {
		r.Status = StatusFail
		r.Err = fmt.Errorf("%w: rc %s on every side, want %s",
			ErrMonfileExit, rc[SideIPA], want)
		return r
	}

	// The stderr rule, the rc's own: a clean replay (rc 0) complained about
	// nothing on any side, and a refusal (rc 1) complained on every one —
	// the complaint is the point, and it is never compared, goip prefixing
	// its name (the T03 record).
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.ErrName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.ErrName(side), err)
			return r
		}
		complaint := strings.TrimSpace(string(b))
		switch {
		case rc[side] == "0" && complaint != "":
			r.Status = StatusFail
			r.Err = fmt.Errorf("%w: %s complained on a clean replay: %s",
				ErrMonfileStderr, side, complaint)
			return r
		case rc[side] != "0" && complaint == "":
			r.Status = StatusFail
			r.Err = fmt.Errorf("%w: %s refused without a complaint",
				ErrMonfileStderr, side)
			return r
		}
	}

	texts := map[string]string{}
	for _, side := range Sides() {
		b, err := os.ReadFile(filepath.Join(dir, c.StdoutName(side)))
		if err != nil {
			r.Status = StatusFail
			r.Err = fmt.Errorf("%s: %w", c.StdoutName(side), err)
			return r
		}
		texts[side] = string(b)
	}

	// The stdout. A golden row is held to its records — each side its own —
	// and a mismatch is a hard fail, T03's hermetic twin: there is no
	// control noise to subtract and nothing to allowlist, the record is the
	// row's whole claim. A `-` row is the three-side equality, the monitor
	// row's own shape (the text refusal's stdouts are empty on every side).
	if c.Golden != "-" {
		for _, side := range Sides() {
			release := ip730Cst
			if side == SideGoip && c.Knob == 0 {
				release = ip720Cst
			}
			b, err := os.ReadFile(filepath.Join(dir, c.GoldenName(release)))
			if err != nil {
				r.Status = StatusFail
				r.Err = fmt.Errorf("%s: %w", c.GoldenName(release), err)
				return r
			}
			if got, want := texts[side], string(b); got != want {
				rec, printed := firstDiffLine(string(b), got)
				r.Status = StatusFail
				r.Err = fmt.Errorf("%w: %s vs %s: record %q, printed %q",
					ErrMonfileGolden, side, c.GoldenName(release),
					rec, printed)
				return r
			}
		}
		r.Stdout = StdoutReport{Command: c.Name, Compared: true}
		return r
	}

	r.Stdout = CompareStdoutWithControl(
		c.Name, texts[SideIPA], texts[SideGoip], texts[SideIPB], al)
	gated := al != nil && al.IsGated(c.Name)
	switch {
	case gated && r.Stdout.Failed():
		r.Status = StatusFail
	case len(r.Stdout.Findings) != 0:
		r.Status = StatusWarn
	}
	return r
}

// firstDiffLine is the first pair of lines that differ, the golden mismatch's
// own evidence — the record's line and the side's, in that order. A side
// that ran out of lines first is named by its end, not by an empty string,
// which would read as "nothing on this side".
func firstDiffLine(record, printed string) (string, string) {
	rs := strings.Split(record, "\n")
	ps := strings.Split(printed, "\n")
	n := len(rs)
	if len(ps) < n {
		n = len(ps)
	}
	for i := 0; i < n; i++ {
		if rs[i] != ps[i] {
			return rs[i], ps[i]
		}
	}
	switch {
	case len(rs) > n:
		return rs[n], "<end of output>"
	case len(ps) > n:
		return "<end of record>", ps[n]
	}
	return "<identical>", "<identical>"
}
