//go:build goip_write

package goipparity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// The monitor comparison's rows (EG1-T01). The texts are the shapes the
// corpus's ev rows print — the carrier row's own .out is the model — with
// the pinned MACs the rows' Setup writes, so the MAC facet is stable here
// the way it is on a run.

// monJoinBlock is the canary join's block, print_addrinfo's shape.
const monJoinBlock = "3: c0    inet mcast 224.0.0.250 scope global \n" +
	"       valid_lft forever preferred_lft forever\n"

// monDeletedBlock is the canary's deletion's block, print_addrinfo's
// `Deleted` shape — one block, the .out's retry shape's first.
const monDeletedBlock = "Deleted 3: c0    inet mcast 224.0.0.250 scope global \n" +
	"       valid_lft forever preferred_lft forever\n"

// monAddrJoinBlock is the canary join's /32 stanza — the RTM_NEWADDR the
// autojoin itself prints beside the mcast stanza's RTM_NEWMULTICAST, so an
// address monitor prints both (V398's capture, the dad row's sides).
const monAddrJoinBlock = "3: c0    inet 224.0.0.250/32 scope global autojoin c0\n" +
	"       valid_lft forever preferred_lft forever\n"

// monAddrDeletedBlock is the same stanza's Deleted — the retry's.
const monAddrDeletedBlock = "Deleted 3: c0    inet 224.0.0.250/32 scope global autojoin c0\n" +
	"       valid_lft forever preferred_lft forever\n"

// monRouteJoinLine is the canary join's local route stanza — the route the
// address brings, which a route monitor prints beside the mcast stanza
// (V398's capture, the prefix row's sides).
const monRouteJoinLine = "local 224.0.0.250 dev c0 table local proto kernel " +
	"scope host src 224.0.0.250 \n"

// monNeighDeletedLine is the canary's IGMPv3 report neighbor's Deleted
// stanza — igmpReportCst's, which a neigh monitor prints at the retry's
// delete (V398's capture, the neigh row's ip_a side).
const monNeighDeletedLine = "Deleted 224.0.0.22 dev c0 lladdr 01:00:5e:00:00:16 NOARP \n"

// monAllJoinBlocks is the canary join's run under ipmonitor's `all`
// banners: the two address stanzas and the route (V398's capture, the all
// row's sides). The neighbor's join stanza never printed — only its
// delete did.
const monAllJoinBlocks = "[ADDR]" + monJoinBlock +
	"[ADDR]" + monAddrJoinBlock +
	"[ROUTE]" + monRouteJoinLine

// monAllDeletedBlocks is the retry's run under the banners: the two
// address stanzas', the route's and the IGMP neighbor's Deletes.
const monAllDeletedBlocks = "[ADDR]" + monDeletedBlock +
	"[ADDR]" + monAddrDeletedBlock +
	"[ROUTE]Deleted " + monRouteJoinLine +
	"[NEIGH]" + monNeighDeletedLine

// monDadBlocks is the dad row's trigger events: the v6 address's tentative
// stanza and its settled one (V398's capture, both ip sides).
const monDadBlocks = "4: d0    inet6 2001:db8:1::1/64 scope global tentative \n" +
	"       valid_lft forever preferred_lft forever\n" +
	"4: d0    inet6 2001:db8:1::1/64 scope global \n" +
	"       valid_lft forever preferred_lft forever\n"

// monAllTriggerBlocks is the all row's trigger events under the banners:
// the link down and the address add (V398's capture, both ip sides — one
// MAC, the pin's, so the case is the retry's alone).
const monAllTriggerBlocks = "[LINK]4: d0: <BROADCAST,NOARP> mtu 1500 qdisc noqueue state DOWN group default \n" +
	"    link/ether 02:00:00:00:20:01 brd ff:ff:ff:ff:ff:ff\n" +
	"[ADDR]4: d0    inet 192.0.2.1/24 scope global d0\n" +
	"       valid_lft forever preferred_lft forever\n"

// monText renders one side's monitor output: `retries` canary
// deletions, the canary join (the block the helper's loop broke on, so the
// LAST canary block the race ever prints), then the trigger's events with
// the first post-up stanza in `upState` — "UP" for the settled shape,
// "LOWERLAYERDOWN" for the carrier transient the plan's noise class 3
// names, whose own flag set carries NO-CARRIER as the measured shape does.
// The retry's own order is the V391 record's and the live run's: the
// deletion the never-printed join's deletion prints, then the re-join
// the loop's next iteration prints, the join last.
func monText(upState string, retries int) string {
	var b strings.Builder
	for i := 0; i < retries; i++ {
		b.WriteString(monDeletedBlock)
	}
	b.WriteString(monJoinBlock)
	b.WriteString("4: r0p@r0: <BROADCAST,MULTICAST> mtu 1500 qdisc noqueue " +
		"state DOWN group default \n" +
		"    link/ether 02:00:00:00:10:01 brd ff:ff:ff:ff:ff:ff\n")
	b.WriteString("Deleted 4: r0p    inet mcast 224.0.0.1 scope global \n" +
		"       valid_lft forever preferred_lft forever\n")
	b.WriteString("5: r0@r0p: <NO-CARRIER,BROADCAST,MULTICAST,UP,M-DOWN> " +
		"mtu 1500 qdisc noqueue state LOWERLAYERDOWN group default \n" +
		"    link/ether 02:00:00:00:10:00 brd ff:ff:ff:ff:ff:ff\n")
	upFlags := "<BROADCAST,MULTICAST,UP,LOWER_UP>"
	if upState == "LOWERLAYERDOWN" {
		upFlags = "<NO-CARRIER,BROADCAST,MULTICAST,UP,M-DOWN>"
	}
	b.WriteString("4: r0p@r0: " + upFlags + " mtu 1500 " +
		"qdisc noqueue state " + upState + " group default \n" +
		"    link/ether 02:00:00:00:10:01 brd ff:ff:ff:ff:ff:ff\n")
	return b.String()
}

// TestCollapseCanary holds the retry's collapse to its rule: the join stays,
// the twins go, everything else is untouched.
func TestCollapseCanary(t *testing.T) {
	tests := []struct {
		description string
		in, want    string
	}{
		{
			description: "positive: the join the loop broke on stays as it is",
			in:          monText("UP", 0),
			want:        monText("UP", 0),
		},
		{
			description: "positive: the retry's deletion before the join collapses",
			in:          monText("UP", 1),
			want:        monText("UP", 0),
		},
		{
			description: "positive: two retries collapse to the one join",
			in:          monText("LOWERLAYERDOWN", 2),
			want:        monText("LOWERLAYERDOWN", 0),
		},
		{
			description: "corner: the Deleted prefix alone is not the canary's — " +
				"the trigger's own Deleted block stays",
			in: "Deleted 4: r0p    inet mcast 224.0.0.1 scope global \n" +
				"       valid_lft forever preferred_lft forever\n",
			want: "Deleted 4: r0p    inet mcast 224.0.0.1 scope global \n" +
				"       valid_lft forever preferred_lft forever\n",
		},
		{
			description: "positive: the address monitor's retry — the /32 " +
				"stanza's Deleted twin collapses with the mcast one " +
				"(V398's dad row)",
			in: monDeletedBlock + monAddrDeletedBlock + monJoinBlock +
				monAddrJoinBlock,
			want: monJoinBlock + monAddrJoinBlock,
		},
		{
			description: "positive: the route monitor's retry — the local " +
				"route's Deleted twin collapses (V398's prefix row)",
			in: monDeletedBlock + "Deleted " + monRouteJoinLine +
				monJoinBlock + monRouteJoinLine,
			want: monJoinBlock + monRouteJoinLine,
		},
		{
			description: "positive: the neigh monitor's retry — the IGMP " +
				"neighbor's Deleted stanza collapses (V398's neigh row)",
			in:   monDeletedBlock + monNeighDeletedLine + monJoinBlock,
			want: monJoinBlock,
		},
		{
			description: "positive: the all monitor's retry, banners and all " +
				"— the four shapes' Deleted run collapses to the join's " +
				"three (V398's all row)",
			in:   monAllDeletedBlocks + monAllJoinBlocks,
			want: monAllJoinBlocks,
		},
		{
			description: "corner: Deleted canary blocks with no join to keep " +
				"go — the helper never breaks its loop without the join, " +
				"and the collapse refuses to invent one",
			in:   monAllDeletedBlocks,
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := collapseCanary(tt.in, "c0"); got != tt.want {
				t.Errorf("collapseCanary:\ngot  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// TestCompareMonitorWithControl holds the monitor stdout comparison's rules
// over the three noise classes: the retry collapsed, the pinned MACs
// compared as they stand, the transient bounded by the controls' own
// disagreement.
func TestCompareMonitorWithControl(t *testing.T) {
	tests := []struct {
		description       string
		ipA, goipTxt, ipB string
		wantFindings      int
	}{
		{
			description: "positive: three identical sides compare clean, canary and all",
			ipA:         monText("UP", 0),
			goipTxt:     monText("UP", 0),
			ipB:         monText("UP", 0),
		},
		{
			description: "positive: the canary retry, on whichever side the race hit " +
				"it, is not a finding",
			ipA:     monText("UP", 0),
			goipTxt: monText("UP", 1),
			ipB:     monText("UP", 2),
		},
		{
			description: "corner: the carrier transient inside the controls' own " +
				"disagreement is D_control, subtracted",
			ipA:     monText("LOWERLAYERDOWN", 0),
			goipTxt: monText("UP", 0),
			ipB:     monText("UP", 0),
		},
		{
			description: "corner: the transient outside the controls' agreement " +
				"is the finding the plan accepts — the goip row's shape " +
				"must lie inside the controls' disagreement",
			ipA:          monText("UP", 0),
			goipTxt:      monText("LOWERLAYERDOWN", 0),
			ipB:          monText("UP", 0),
			wantFindings: 1,
		},
		{
			description: "negative: a stanza goip prints that ip does not is a " +
				"presence finding, unsuppressible",
			ipA: monText("UP", 0),
			goipTxt: monText("UP", 0) + "5: r0@r0p: <BROADCAST,MULTICAST,UP,LOWER_UP> " +
				"mtu 1500 qdisc noqueue state UP group default \n" +
				"    link/ether 02:00:00:00:10:00 brd ff:ff:ff:ff:ff:ff\n",
			ipB: monText("UP", 0),
			// Nine facets move together: the line count, the ifname and the
			// ifindex, the MAC set (the stanza's own address and the brd), and
			// the mtu, qdisc, group, brd and state keywords. One finding per
			// facet is the facet machinery's own rule - a finding names a
			// facet's whole symmetric difference, not one element of it.
			wantFindings: 9,
		},
		{
			description: "negative: a MAC the row did not pin is the finding the " +
				"pin exists to make catchable",
			ipA: monText("UP", 0),
			goipTxt: strings.ReplaceAll(monText("UP", 0), "02:00:00:00:10:01",
				"02:00:00:00:20:01"),
			ipB:          monText("UP", 0),
			wantFindings: 1,
		},
		{
			description: "positive: the address monitor's retry, on the goip " +
				"side the race hit, is not a finding — the /32 stanza's " +
				"Deleted twin collapses (V398's dad row, the live run's " +
				"WARN)",
			ipA: monJoinBlock + monAddrJoinBlock + monDadBlocks,
			goipTxt: monDeletedBlock + monAddrDeletedBlock + monJoinBlock +
				monAddrJoinBlock + monDadBlocks,
			ipB: monJoinBlock + monAddrJoinBlock + monDadBlocks,
		},
		{
			description: "positive: the all monitor's retry, banners and all, " +
				"is not a finding — the four shapes' Deleted run " +
				"collapses (V398's all row, the live run's WARN)",
			ipA: monAllJoinBlocks + monAllTriggerBlocks,
			goipTxt: monAllDeletedBlocks + monAllJoinBlocks +
				monAllTriggerBlocks,
			ipB: monAllJoinBlocks + monAllTriggerBlocks,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := CompareMonitorWithControl("monitor link maddress carrier", "c0",
				tt.ipA, tt.goipTxt, tt.ipB, nil)
			if len(r.Findings) != tt.wantFindings {
				t.Errorf("Findings = %d, want %d:\n", len(r.Findings), tt.wantFindings)
				for _, d := range r.Findings {
					t.Errorf("  %s", d)
				}
			}
			if !r.Compared {
				t.Errorf("Compared = false, want true")
			}
		})
	}
}

// writeMonRow writes one monitor row's nine files into dir: each side's
// .out, .rc and .err. The refusal rows' .err holds the trigger's own
// complaint, which is not the helper's and must not fail the floor.
func writeMonRow(t *testing.T, dir string, c Command, out, errText, rc string) {
	t.Helper()
	for _, side := range Sides() {
		if err := os.WriteFile(filepath.Join(dir, c.StdoutName(side)),
			[]byte(out), 0o600); err != nil {
			t.Fatalf("%s: %v", c.StdoutName(side), err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.RCName(side)),
			[]byte(rc), 0o600); err != nil {
			t.Fatalf("%s: %v", c.RCName(side), err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.ErrName(side)),
			[]byte(errText), 0o600); err != nil {
			t.Fatalf("%s: %v", c.ErrName(side), err)
		}
	}
}

// writeCleanMonitorRow writes one monitor row's clean nine files: the
// three sides' identical settled stdout, an empty .err and rc 0 — the row
// TestRender's "every implemented command clean" setup writes for the
// table's monitor rows, the write rows' writeCleanWriteRow shape.
func writeCleanMonitorRow(t *testing.T, dir string, c Command) {
	t.Helper()
	// The row's own declared rc, so a refusal row's clean fixture carries
	// the 1 the kernel answered (V398: the esrch and eexist rows).
	writeMonRow(t, dir, c, monText("UP", 0), "", strconv.Itoa(c.MonitorExpectRC))
}

// monfileDirCst is the committed monitor files' directory: the EG2 rows'
// inputs and records.
const monfileDirCst = "../goip/testdata/monitor"

// monfileRowsFor finds the table's carrier rows: the =1 crafted row, the =0
// row the versions print differently, and the text refusal.
func monfileRowsFor(t *testing.T) (Command, Command, Command) {
	t.Helper()
	fast, err := Lookup("monitor file bond-partner-fast.nl")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	hibyte, err := Lookup("monitor file bond-partner-hibyte.nl")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	text, err := Lookup("monitor file notnetlink.txt")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	return fast, hibyte, text
}

// TestCompareMonfileRow holds the offline row's own floor: the rc rule
// (agree, then equal the declared one), the stderr rule (a clean replay
// complained about nothing, a refusal complained on every side), and the
// records (each side its own — the =0 row's goip side the .ip720 one, the
// versions' difference the row's whole point).
func TestCompareMonfileRow(t *testing.T) {
	fast, hibyte, text := monfileRowsFor(t)

	t.Run("positive: a clean =1 row passes, every side its .ip730 record", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, fast)
		r := compareMonfileRow(dir, fast, nil)
		if r.Status != StatusPass {
			t.Fatalf("Status = %s (%v), want PASS", r.Status, r.Err)
		}
		if !r.Stdout.Compared {
			t.Error("the stdout report says it was not compared")
		}
	})

	t.Run("positive: a clean =0 row passes, goip held to the .ip720 record the ip sides do not print", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, hibyte)
		r := compareMonfileRow(dir, hibyte, nil)
		if r.Status != StatusPass {
			t.Fatalf("Status = %s (%v), want PASS", r.Status, r.Err)
		}
	})

	t.Run("positive: the text refusal passes on the declared rc and the complaints", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, text)
		r := compareMonfileRow(dir, text, nil)
		if r.Status != StatusPass {
			t.Fatalf("Status = %s (%v), want PASS", r.Status, r.Err)
		}
		if r.MonitorRC != "1" {
			t.Errorf("MonitorRC = %q, want the declared 1", r.MonitorRC)
		}
	})

	t.Run("negative: a golden mismatch fails naming the side and the first differing line", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, hibyte)
		// goip prints the .ip730 record (319) where its knob's .ip720 one
		// holds 63 — the exact shape the =0 row exists to catch.
		rec := monfileRead(t, hibyte.GoldenName(ip730Cst))
		monfileWriteSide(t, dir, hibyte, SideGoip, string(rec), "", "0")
		r := compareMonfileRow(dir, hibyte, nil)
		if r.Status != StatusFail {
			t.Fatalf("Status = %s, want FAIL", r.Status)
		}
		for _, want := range []string{ErrMonfileGolden.Error(), "goip",
			"ad_partner_oper_port_state 63", "ad_partner_oper_port_state 319"} {
			if !strings.Contains(r.Err.Error(), want) {
				t.Errorf("error %q does not name %q", r.Err, want)
			}
		}
	})

	t.Run("negative: the three sides' rc disagree", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, fast)
		monfileWriteSide(t, dir, fast, SideGoip, "", "", "1")
		r := compareMonfileRow(dir, fast, nil)
		if r.Status != StatusFail || !strings.Contains(r.Err.Error(),
			ErrMonfileSide.Error()) {
			t.Fatalf("Status = %s (%v), want the sides' disagreement", r.Status, r.Err)
		}
	})

	t.Run("negative: the agreed rc is not the declared one", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, fast)
		for _, side := range Sides() {
			monfileWriteSide(t, dir, fast, side, "", "", "1")
		}
		r := compareMonfileRow(dir, fast, nil)
		if r.Status != StatusFail || !strings.Contains(r.Err.Error(),
			ErrMonfileExit.Error()) {
			t.Fatalf("Status = %s (%v), want the unexpected exit", r.Status, r.Err)
		}
	})

	t.Run("negative: a complaint on a clean replay fails naming it", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, fast)
		rec := string(monfileRead(t, fast.GoldenName(ip730Cst)))
		monfileWriteSide(t, dir, fast, SideGoip, rec, "goip: no", "0")
		r := compareMonfileRow(dir, fast, nil)
		if r.Status != StatusFail || !strings.Contains(r.Err.Error(),
			ErrMonfileStderr.Error()) {
			t.Fatalf("Status = %s (%v), want the stderr rule", r.Status, r.Err)
		}
	})

	t.Run("negative: a refusal without a complaint fails naming the side", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, text)
		monfileWriteSide(t, dir, text, SideIPB, "", "", "1")
		r := compareMonfileRow(dir, text, nil)
		if r.Status != StatusFail || !strings.Contains(r.Err.Error(),
			ErrMonfileStderr.Error()) {
			t.Fatalf("Status = %s (%v), want the stderr rule", r.Status, r.Err)
		}
	})

	t.Run("boundary: the three-side row's divergence is a finding, the monitor row's own rule", func(t *testing.T) {
		dir := t.TempDir()
		writeCleanMonfileRow(t, dir, text)
		// One side renders the text file's bytes (it cannot, which is the
		// point — the stdout comparison is what would catch a goip that
		// printed something anyway). The complaint stays, so the stderr
		// rule holds and the divergence is the row's finding.
		monfileWriteSide(t, dir, text, SideGoip, "something",
			"goip: monitor file: !!!malformed message: len=16 @16", "1")
		r := compareMonfileRow(dir, text, nil)
		if r.Status != StatusWarn {
			t.Fatalf("Status = %s (%v), want WARN", r.Status, r.Err)
		}
		if !r.Stdout.Failed() || len(r.Stdout.Findings) != 1 {
			t.Errorf("findings = %v, want the one line-count divergence", r.Stdout.Findings)
		}
	})
}

// monfileWriteSide writes one side's three files — writeMonRow's shape, one
// side at a time, because a monfile row's three sides print three different
// texts (a =0 row's goip side its own record, the refusal's complaint its
// own name).
func monfileWriteSide(t *testing.T, dir string, c Command,
	side, out, errText, rc string,
) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, c.StdoutName(side)),
		[]byte(out), 0o600); err != nil {
		t.Fatalf("%s: %v", c.StdoutName(side), err)
	}
	if err := os.WriteFile(filepath.Join(dir, c.RCName(side)),
		[]byte(rc), 0o600); err != nil {
		t.Fatalf("%s: %v", c.RCName(side), err)
	}
	if err := os.WriteFile(filepath.Join(dir, c.ErrName(side)),
		[]byte(errText), 0o600); err != nil {
		t.Fatalf("%s: %v", c.ErrName(side), err)
	}
}

// writeCleanMonfileRow writes one monfile row's clean files — the row
// TestRender's "every implemented command clean" setup writes for the
// table's monfile rows. A golden row's three sides print their own records
// (the ip sides the .ip730 one, the goip side the one its knob names), and
// the records land beside the captures as the driver ships them — the
// committed files ARE the fixture, the row's whole claim being that the
// tools print them. The text refusal's stdout is empty, its rc the declared
// 1, its .err each side's own complaint (goip prefixing its name, which is
// why the comparator never compares them).
func writeCleanMonfileRow(t *testing.T, dir string, c Command) {
	t.Helper()
	if c.Golden == "-" {
		for _, side := range Sides() {
			complaint := "!!!malformed message: len=16 @16\n"
			if side == SideGoip {
				complaint = "goip: monitor file: " + complaint
			}
			monfileWriteSide(t, dir, c, side, "", complaint,
				strconv.Itoa(c.MonitorExpectRC))
		}
		return
	}
	for _, side := range Sides() {
		release := ip730Cst
		if side == SideGoip && c.Knob == 0 {
			release = ip720Cst
		}
		rec := monfileRead(t, c.GoldenName(release))
		monfileWriteSide(t, dir, c, side, string(rec), "", "0")
	}
	for _, release := range []string{ip730Cst, ip720Cst} {
		if release == ip720Cst && c.Knob != 0 {
			continue
		}
		rec := monfileRead(t, c.GoldenName(release))
		if err := os.WriteFile(filepath.Join(dir, c.GoldenName(release)),
			rec, 0o600); err != nil {
			t.Fatalf("%s: %v", c.GoldenName(release), err)
		}
	}
}

// monfileRead reads one committed monitor file by basename.
func monfileRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(monfileDirCst, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return b
}

// monitorRowFor finds the table's carrier row, the EG1-T01 probe's own.
func monitorRowFor(t *testing.T) Command {
	t.Helper()
	c, err := Lookup("monitor link maddress carrier")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	return c
}

// TestCompareMonitorRow holds the floor: the helper's own complaint fails
// the row on any side, the three rcs must agree, and the agreement — not the
// value — is the rule, which is what makes the refusal rows legal.
func TestCompareMonitorRow(t *testing.T) {
	row := monitorRowFor(t)

	t.Run("positive: a clean row passes and names the agreed rc", func(t *testing.T) {
		dir := t.TempDir()
		writeMonRow(t, dir, row, monText("UP", 0), "", "0")
		r := compareMonitorRow(dir, row, nil)
		if r.Status != StatusPass {
			t.Fatalf("Status = %s (%v), want PASS", r.Status, r.Err)
		}
		if r.MonitorRC != "0" {
			t.Errorf("MonitorRC = %q, want 0", r.MonitorRC)
		}
		if len(r.Stdout.Findings) != 0 {
			for _, d := range r.Stdout.Findings {
				t.Errorf("finding: %s", d)
			}
		}
	})

	t.Run("positive: the refusal row's rc 1 on every side is the row's own "+
		"expect, not the comparator's to fail",
		func(t *testing.T) {
			dir := t.TempDir()
			// The trigger's own complaint is not the helper's: the refusal
			// rows land it in the same .err, and the floor must not read it.
			writeMonRow(t, dir, row, monJoinBlock,
				"ip route del 192.0.2.128/32 dev c0: RTNETLINK answers: "+errESRCHCst+"\n",
				"1")
			refusal := row
			refusal.MonitorExpectRC = 1
			r := compareMonitorRow(dir, refusal, nil)
			if r.Status != StatusPass {
				t.Fatalf("Status = %s (%v), want PASS", r.Status, r.Err)
			}
			if r.MonitorRC != "1" {
				t.Errorf("MonitorRC = %q, want 1", r.MonitorRC)
			}
		})

	t.Run("negative: the helper's own complaint is the floor, and fails the "+
		"row naming the side",
		func(t *testing.T) {
			dir := t.TempDir()
			writeMonRow(t, dir, row, monText("UP", 0), "", "0")
			errPath := filepath.Join(dir, row.ErrName(SideGoip))
			if err := os.WriteFile(errPath,
				[]byte("xtcp2-nl-ipmon: no match for r0@r0p: .*state UP\n"), 0o600); err != nil {
				t.Fatalf("%s: %v", errPath, err)
			}
			r := compareMonitorRow(dir, row, nil)
			if r.Status != StatusFail {
				t.Fatalf("Status = %s, want FAIL", r.Status)
			}
			if !strings.Contains(r.Err.Error(), "no match for") {
				t.Errorf("Err = %v, want it naming the complaint", r.Err)
			}
		})

	t.Run("negative: the three sides' rc must agree, whatever the value",
		func(t *testing.T) {
			dir := t.TempDir()
			writeMonRow(t, dir, row, monJoinBlock, "", "0")
			rcPath := filepath.Join(dir, row.RCName(SideGoip))
			if err := os.WriteFile(rcPath, []byte("1"), 0o600); err != nil {
				t.Fatalf("%s: %v", rcPath, err)
			}
			r := compareMonitorRow(dir, row, nil)
			if r.Status != StatusFail {
				t.Fatalf("Status = %s, want FAIL", r.Status)
			}
			if !strings.Contains(r.Err.Error(), "goip=1") {
				t.Errorf("Err = %v, want it naming the sides' rcs", r.Err)
			}
		})

	t.Run("negative: a missing file is MISSING, named", func(t *testing.T) {
		dir := t.TempDir()
		// No files at all: the whole expected set is absent.
		r := compareOne(dir, row, nil)
		if r.Status != StatusMissing {
			t.Fatalf("Status = %s, want MISSING", r.Status)
		}
		want := 3 * 3 // .out, .rc and .err per side, none of them present.
		if len(r.Absent) != want {
			t.Errorf("Absent = %v, want %d names", r.Absent, want)
		}
	})

	t.Run("corner: a gated monitor row with a finding fails, the dump rows' "+
		"own gating rule",
		func(t *testing.T) {
			dir := t.TempDir()
			writeMonRow(t, dir, row, monText("UP", 0), "", "0")
			goipPath := filepath.Join(dir, row.StdoutName(SideGoip))
			if err := os.WriteFile(goipPath,
				[]byte(monText("LOWERLAYERDOWN", 0)), 0o600); err != nil {
				t.Fatalf("%s: %v", goipPath, err)
			}
			al, err := nlparity.LoadAllowlist([]byte(fmt.Sprintf(`{
  "_comment": ["test fixture: internal/goiparity/monitor_test.go"],
  "entries": [],
  "gated_commands": [%q]
}`, row.Name)))
			if err != nil {
				t.Fatalf("LoadAllowlist: %v", err)
			}
			r := compareMonitorRow(dir, row, al)
			if r.Status != StatusFail {
				t.Fatalf("Status = %s, want FAIL (gated, a finding)", r.Status)
			}
		})
}

// errESRCHCst is the kernel's ESRCH spelling, as `ip` renders it on a
// route delete that meets nothing.
const errESRCHCst = "No such process"

// TestMonitorGateReview holds PR 358's review findings: a helper exit that
// is not the row's declared rc fails even when the three sides agree, and a
// wrong multicast group (IPv4 or IPv6) fails a gated row, while the same
// group moving between the two ip controls is D_control's.
//
// go test -tags goip_write ./internal/goipparity/ -run TestMonitorGateReview
func TestMonitorGateReview(t *testing.T) {
	const v6 = "Deleted 4: r0p    inet6 mcast ff02::1:ff00:1001 scope link \n" +
		"       valid_lft forever preferred_lft forever\n"
	ref := monText("UP", 0) + v6
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatalf("EmbeddedAllowlist: %v", err)
	}
	row := monitorRowFor(t)
	if !al.IsGated(row.Name) {
		t.Fatalf("%q is not gated; the rows below need it gated", row.Name)
	}
	type expected struct {
		status Status
		err    error // nil: no error
	}
	tests := []struct {
		description string
		expectRC    int
		rc          string
		errText     string
		goip, ipB   string // "" is ref
		expected    expected
	}{
		{"positive: clean row, rc 0", 0, "0", "", "", "", expected{StatusPass, nil}},
		{"positive: refusal row, rc 1 declared", 1, "1", "", "", "", expected{StatusPass, nil}},
		{"negative: killed helper, rc 137 on every side", 0, "137", "Killed\n", monJoinBlock, monJoinBlock,
			expected{StatusFail, ErrMonitorExit}},
		{"negative: usage error, rc 2 on every side", 0, "2", "", monJoinBlock, monJoinBlock,
			expected{StatusFail, ErrMonitorExit}},
		{"negative: not executable, rc 126", 0, "126", "", "", "", expected{StatusFail, ErrMonitorExit}},
		{"negative: not found, rc 127", 0, "127", "", "", "", expected{StatusFail, ErrMonitorExit}},
		{"boundary: rc 1 on a row that declares 0", 0, "1", "", "", "", expected{StatusFail, ErrMonitorExit}},
		{"boundary: rc 0 on a refusal row", 1, "0", "", "", "", expected{StatusFail, ErrMonitorExit}},
		{"negative: wrong IPv4 group", 0, "0", "",
			strings.ReplaceAll(ref, "224.0.0.1 scope", "224.0.0.2 scope"), "", expected{StatusFail, nil}},
		{"negative: wrong IPv6 group", 0, "0", "",
			strings.ReplaceAll(ref, "ff02::1:ff00:1001", "ff02::1:ff00:1002"), "", expected{StatusFail, nil}},
		{"negative: a group event dropped", 0, "0", "",
			strings.ReplaceAll(ref, v6, ""), "", expected{StatusFail, nil}},
		{"corner: Deleted dropped from the group event", 0, "0", "",
			strings.ReplaceAll(ref, "Deleted 4: r0p    inet mcast", "4: r0p    inet mcast"), "",
			expected{StatusFail, nil}},
		{"corner: the same group drift on ip_b is control noise", 0, "0", "",
			strings.ReplaceAll(ref, "224.0.0.1 scope", "224.0.0.2 scope"),
			strings.ReplaceAll(ref, "224.0.0.1 scope", "224.0.0.3 scope"), expected{StatusPass, nil}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := t.TempDir()
			c := row
			c.MonitorExpectRC = tc.expectRC
			writeMonRow(t, dir, c, ref, tc.errText, tc.rc)
			for side, text := range map[string]string{SideGoip: tc.goip, SideIPB: tc.ipB} {
				if text == "" {
					continue
				}
				if err := os.WriteFile(filepath.Join(dir, c.StdoutName(side)), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := compareOne(dir, c, al)
			if r.Status != tc.expected.status {
				t.Fatalf("Status = %s (%v, findings %v), want %s",
					r.Status, r.Err, r.Stdout.Findings, tc.expected.status)
			}
			if tc.expected.err != nil && !errors.Is(r.Err, tc.expected.err) {
				t.Errorf("Err = %v, want %v", r.Err, tc.expected.err)
			}
		})
	}
}
