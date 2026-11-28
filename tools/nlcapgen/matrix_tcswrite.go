package main

import (
	"slices"
	"strings"
)

// The scheduler write space (gotc 18C): `tc qdisc add|change|replace|
// delete` and `tc class add|change|replace|delete` of increment 15's nine
// kinds (drr, qfq, hfsc, ets, mqprio, taprio, multiq, cbs, etf), in one
// corpus directory, ws/tcswrite.
//
// tc's side is each kind's parse_qopt/parse_copt in tc/q_<kind>.c at
// v7.2.0, through 17's tc_qdisc_modify and tc_class_modify. The kernel's
// side is each net/sched/sch_<kind>.c init, change and class change.
//
// Each write is the captured command, its setup in Pre, and a readback
// (`tc -d qdisc show`, plus `tc -d class show` for classes) records what
// the kernel kept. The rows pin the plan's leads
// (docs/netlink/upstream/iproute2-tc-write.md, W27-W41): the ets priomap
// narrowed to u8 (W27), mqprio's summed queue pairs (W30), mode only after
// a nonzero hw (W31), invarg's rc 255 (W33), taprio's silent base-time
// break (W34), its messageless flags error (W35), map and queues dropped
// with no num_tc (W36), hfsc's 32-bit convex d (W39) and unchecked concave
// m1 (W40), and its unchecked curve repeats and double error (W41). The
// leads where tc overruns memory or crashes (W26, W28, W29, W38) are unit
// rows only: their captures would hold stack bytes or a core.
//
// multiq, mqprio and taprio need a multiqueue device: d1 has 8 tx queues.
// taprio's base-time is fixed in the past, so its schedule is the same on
// every run. Writes are plain only. Determinism: explicit handles, fixed
// MACs, no packets.

// tcSwriteModules are the qdisc modules the rows use.
var tcSwriteModules = []string{
	"sch_cbs", "sch_drr", "sch_etf", "sch_ets", "sch_hfsc", "sch_mqprio", "sch_multiq", "sch_qfq", "sch_taprio",
}

// tcSwriteDevs are the dummies every row has: d0 with one queue, d1 with 8.
var tcSwriteDevs = []string{tcDummies("d0", "d1/8")}

// tcSwritePre is the dummies plus setup lines.
func tcSwritePre(lines ...string) []string {
	return append(append([]string{}, tcSwriteDevs...), lines...)
}

// tcSwriteTaprio is the head of every taprio add on d1.
const tcSwriteTaprio = "taprio num_tc 2 map 0 0 1 1 queues 4@0 4@4"

// tcSwriteMq is mqprio's head, in software mode unless a row says hw 1.
const tcSwriteMq = "mqprio num_tc 2 map 0 0 1 1 queues 4@0 4@4"

// tcSwriteSched is taprio's fixed schedule: a past base-time, two entries.
const tcSwriteSched = "base-time 1000000000 sched-entry S 01 300000 sched-entry S 02 200000"

// tcSwriteQdisc is one qdisc kind's add bodies (after "root handle 1:")
// on its device, and whether change and replace succeed. A kind with no
// kernel change op (mqprio, etf) refuses them only when options are sent
// (K46): drr, qfq and multiq send none, so theirs succeed.
type tcSwriteQdisc struct {
	name   string
	dev    string
	body   []string
	change bool
}

// tcSwriteKinds are each kind's add bodies, each documented option at
// least once.
var tcSwriteKinds = []tcSwriteQdisc{
	{"drr", "d0", []string{"drr"}, true},
	{"qfq", "d0", []string{"qfq"}, true},
	{"multiq", "d1", []string{"multiq"}, true},
	{"hfsc", "d0", []string{"hfsc", "hfsc default 10"}, true},
	{"ets", "d0", []string{
		"ets bands 3 strict 1 quanta 1500 3000 priomap 2 1 0",
		"ets strict 3",
		"ets quanta 1000 2000",
		"ets bands 4 strict 2 priomap 3 2 1 0 3 2 1 0 3 2 1 0 3 2 1 0",
	}, true},
	{"mqprio", "d1", []string{tcSwriteMq + " hw 0"}, false},
	{"taprio", "d1", []string{
		tcSwriteTaprio + " " + tcSwriteSched + " clockid CLOCK_TAI",
		tcSwriteTaprio + " " + tcSwriteSched + " cycle-time 600000 cycle-time-extension 1000 clockid CLOCK_TAI",
		tcSwriteTaprio + " base-time 1000000000 sched-entry S 01 300000 flags 0x1 txtime-delay 200000 clockid CLOCK_TAI",
		tcSwriteTaprio + " base-time 1000000000 sched-entry H 01 300000 sched-entry R 02 200000 max-sdu 0 0 clockid CLOCK_TAI",
	}, true},
	{"cbs", "d0", []string{
		"cbs idleslope 20000 sendslope -980000 hicredit 30 locredit -1470",
		"cbs idleslope 1000 sendslope -999000 hicredit 10 locredit -20 offload 0",
	}, true},
	{"etf", "d0", []string{
		"etf clockid CLOCK_TAI",
		"etf clockid CLOCK_TAI delta 300000 skip_sock_check",
		"etf clockid CLOCK_TAI delta 300000 deadline_mode",
		"etf clockid CLOCK_TAI delta 200000 deadline_mode skip_sock_check",
	}, false},
}

// tcSwriteClass is a classful kind's class bodies (after the kind word's
// classid), under its qdisc on d0.
var tcSwriteClasses = []struct {
	name  string
	qdisc string
	body  []string
}{
	{"drr", "drr", []string{"drr", "drr quantum 1514", "drr quantum 9k"}},
	{"qfq", "qfq", []string{"qfq", "qfq weight 30 maxpkt 9000", "qfq weight 1"}},
	{"hfsc", "hfsc default 10", []string{
		"hfsc sc rate 10mbit ul rate 20mbit",
		"hfsc rt m1 2mbit d 10ms m2 1mbit ls m2 3mbit",
		"hfsc sc umax 1500 dmax 10ms rate 1mbit",
		"hfsc rt umax 1500 dmax 50ms rate 10mbit",
		"hfsc ls m1 0 d 5ms m2 2mbit ul m2 4mbit",
	}},
}

// tcswriteSpace: the qdisc and class writes of the increment-15 kinds.
func tcswriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, name, dev, words string, pre []string, class bool) {
		val := bc(kind, name, words, pre)
		cmds = append(cmds, val)
		r := []readback{{Name: "dump", Cmd: "tc -d qdisc show dev " + dev}}
		if class {
			r = append(r, readback{Name: "class", Cmd: "tc -d class show dev " + dev})
		}
		rb[val.Name] = r
	}
	// A kind with no kernel change op gives EINVAL on a change or replace
	// that carries options (K31, K46).
	var verbBad []badValue
	noChange := expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}
	for _, k := range tcSwriteKinds {
		root := "dev " + k.dev + " root handle 1: "
		for i, body := range k.body {
			add(brPos, k.name+string(rune('0'+i)), k.dev, "qdisc add "+root+body, tcSwriteDevs, false)
		}
		pre := tcSwritePre("tc qdisc add " + root + k.body[0])
		last := k.body[len(k.body)-1]
		for _, verb := range []string{"change", "replace"} {
			words := "qdisc " + verb + " " + root + last
			if !k.change {
				verbBad = append(verbBad, brBad(k.name+"-"+verb, words, pre, noChange,
					k.name+" has no change op: EINVAL, rc 2 (K31)"))
				continue
			}
			add(brPos, k.name+"-"+verb, k.dev, words, pre, false)
		}
		add(brPos, k.name+"-delete", k.dev, "qdisc delete dev "+k.dev+" root", pre, false)
	}
	// Classes: each body added, then change, replace and delete of the first.
	for _, c := range tcSwriteClasses {
		qpre := tcSwritePre("tc qdisc add dev d0 root handle 1: " + c.qdisc)
		for i, body := range c.body {
			add(brPos, c.name+"-class"+string(rune('0'+i)), "d0",
				"class add dev d0 parent 1: classid 1:10 "+body, qpre, true)
		}
		cpre := append(slices.Clone(qpre), "tc class add dev d0 parent 1: classid 1:10 "+c.body[0])
		last := c.body[len(c.body)-1]
		add(brPos, c.name+"-class-change", "d0", "class change dev d0 parent 1: classid 1:10 "+last, cpre, true)
		add(brPos, c.name+"-class-replace", "d0", "class replace dev d0 parent 1: classid 1:10 "+last, cpre, true)
		add(brPos, c.name+"-class-delete", "d0", "class delete dev d0 classid 1:10", cpre, true)
	}
	etsPre := tcSwritePre("tc qdisc add dev d0 root handle 1: ets bands 3 strict 1")
	add(brPos, "ets-class-change", "d0", "class change dev d0 classid 1:3 ets quantum 2000", etsPre, true)
	add(brPos, "ets-class-replace", "d0", "class replace dev d0 classid 1:2 ets quantum 3000", etsPre, true)
	// The plan's leads.
	add(brBoundary, "w27-priomap", "d0", "qdisc add dev d0 root handle 1: ets bands 3 priomap 256 1 2", tcSwriteDevs, false)
	add(brCorner, "w3-ets", "d0", "qdisc add dev d0 root handle 1: ets bands 0 bands 3", tcSwriteDevs, false)
	add(brCorner, "w3-hfsc", "d0", "qdisc add dev d0 root handle 1: hfsc default 0 default 5", tcSwriteDevs, false)
	add(brCorner, "w3-cbs", "d0", "qdisc add dev d0 root handle 1: cbs hicredit 0 hicredit 5", tcSwriteDevs, false)
	add(brCorner, "w3-etf", "d0", "qdisc add dev d0 root handle 1: etf clockid CLOCK_TAI delta 0 delta 5", tcSwriteDevs, false)
	add(brCorner, "w3-taprio", "d1",
		"qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" sched-entry S 01 300000 cycle-time 0 cycle-time 600000 clockid CLOCK_TAI",
		tcSwriteDevs, false)
	hfscPre := tcSwritePre("tc qdisc add dev d0 root handle 1: hfsc")
	add(brBoundary, "w39-umax", "d0", "class add dev d0 parent 1: classid 1:10 hfsc sc umax 5000 dmax 100ms rate 100mbit", hfscPre, true)
	add(brBoundary, "w40-m1", "d0", "class add dev d0 parent 1: classid 1:10 hfsc rt umax 100000 dmax 1us rate 1kbit", hfscPre, true)
	add(brCorner, "w41-repeat", "d0", "class add dev d0 parent 1: classid 1:10 hfsc rt m2 1mbit sc m2 2mbit", hfscPre, true)
	// A batch: a qdisc and two classes.
	cmds = append(cmds,
		bb(brPos, "batch", "hfsc", "", false, batchFile(
			"qdisc add dev d0 root handle 1: hfsc default 10",
			"class add dev d0 parent 1: classid 1:1 hfsc sc rate 10mbit ul rate 20mbit",
			"class add dev d0 parent 1:1 classid 1:10 hfsc rt m2 1mbit ls m2 1mbit"), tcSwriteDevs),
	)
	rb[cmds[len(cmds)-1].Name] = []readback{{Name: "dump", Cmd: "tc -d qdisc show dev d0"}, {Name: "class", Cmd: "tc -d class show dev d0"}}

	tool1 := expect{RC: intp(1), RefusedBy: refIproute2}
	invarg := expect{RC: intp(255), RefusedBy: refIproute2}
	kEINVAL := expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}
	drrPre := tcSwritePre("tc qdisc add dev d0 root handle 1: drr")
	bad := slices.Concat([]badValue{
		brBad("drr-bogus", "qdisc add dev d0 root handle 1: drr bogus", tcSwriteDevs, tool1, "What is \"bogus\"?, rc 1 (W4)"),
		brBad("drr-q0", "class add dev d0 parent 1: classid 1:10 drr quantum 0", drrPre, kEINVAL,
			"the kernel refuses a zero quantum"),
		brBad("drr-cbogus", "class add dev d0 parent 1: classid 1:10 drr bogus", drrPre, tool1, "class usage, rc 1"),
		brBad("qfq-weight", "class add dev d0 parent 1: classid 1:10 qfq weight zz",
			tcSwritePre("tc qdisc add dev d0 root handle 1: qfq"), tool1, "Illegal \"weight\", rc 1"),
		brBad("multiq-bands", "qdisc add dev d1 root handle 1: multiq bands 4", tcSwriteDevs, tool1,
			"multiq takes no options (K27), rc 1"),
		brBad("multiq-class", "class add dev d1 parent 1: classid 1:1 multiq",
			tcSwritePre("tc qdisc add dev d1 root handle 1: multiq"), tool1, "multiq is classless, rc 1"),
		brBad("w41-twoerr", "class add dev d0 parent 1: classid 1:10 hfsc rt m1 bogus m2 1mbit", hfscPre, tool1,
			"a failed sc1 is retried as sc2: two errors (W41)"),
		brBad("w16-m2", "class add dev d0 parent 1: classid 1:10 hfsc rt m2 40gbit", hfscPre, tool1,
			"hfsc rates are 32-bit (W16)"),
		brBad("w9-pct", "class add dev d0 parent 1: classid 1:10 hfsc ls m2 10%", hfscPre, tool1,
			"a percent rate on a dummy with no speed (W9)"),
		brBad("hfsc-bogus", "class add dev d0 parent 1: classid 1:10 hfsc bogus", hfscPre, tool1, "hfsc usage, rc 1"),
		brBad("ets-cover", "qdisc add dev d0 root handle 1: ets bands 2 quanta 1 2 3", tcSwriteDevs, tool1,
			"not enough bands for the quanta"),
		brBad("ets-oob", "qdisc add dev d0 root handle 1: ets bands 2 priomap 2", tcSwriteDevs, tool1,
			"a priomap band out of bounds"),
		brBad("ets-none", "qdisc add dev d0 root handle 1: ets", tcSwriteDevs, tool1, "no bands, quanta or strict"),
		brBad("ets-strictq", "class change dev d0 classid 1:1 ets quantum 2000", etsPre, kEINVAL,
			"a strict band has no quantum"),
		brBad("mq-nohw", "qdisc add dev d1 root handle 1: "+tcSwriteMq, tcSwriteDevs, kEINVAL,
			"hw defaults to 1: a dummy has no offload"),
		brBad("w33-bogus", "qdisc add dev d1 root handle 1: mqprio bogus", tcSwriteDevs, invarg,
			"an unknown word goes to invarg: rc 255 (W33)"),
		brBad("mq-numtc", "qdisc add dev d1 root handle 1: mqprio num_tc x", tcSwriteDevs, tool1,
			"Illegal \"num_tc\", rc 1 (W33's contrast)"),
		brBad("w31-hw-first", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" hw 0 mode channel", tcSwriteDevs, invarg,
			"mode after hw 0 is unknown: rc 255 (W31)"),
		brBad("w31-mode-first", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" mode channel hw 0", tcSwriteDevs, kEINVAL,
			"mode before hw 0 is sent: the kernel's EINVAL (W31)"),
		brBad("w30-queues", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" queues 4@0 4@4 hw 0", tcSwriteDevs, tool1,
			"queues twice sums the pair count (W30)"),
		brBad("mq-fp", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" fp E P hw 0", tcSwriteDevs, kEINVAL,
			"fp needs hardware mode"),
		brBad("w32-rates", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" mode channel shaper bw_rlimit min_rate 1mbit hw 1",
			tcSwriteDevs, kEINVAL, "one min_rate for two classes is sent (W32)"),
		brBad("mq-rates", "qdisc add dev d1 root handle 1: "+tcSwriteMq+" mode channel shaper bw_rlimit min_rate 1mbit 2mbit max_rate 5mbit 6mbit hw 1",
			tcSwriteDevs, kEINVAL, "rates need hardware offload"),
		brBad("taprio-sq", "qdisc add dev d0 root handle 1: taprio num_tc 2 map 0 0 1 1 queues 1@0 1@0 "+tcSwriteSched+" clockid CLOCK_TAI",
			tcSwriteDevs, expect{RC: intp(2), Errno: "ENOTSUP", RefusedBy: refKernel}, "taprio needs a multiqueue device"),
		brBad("w34-basetime", "qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" base-time zz sched-entry S 01 300000 clockid CLOCK_TAI",
			tcSwriteDevs, kEINVAL, "a bad base-time ends the parse silently: no entries sent (W34)"),
		brBad("w34-cycle", "qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" cycle-time zz sched-entry S 01 300000 clockid CLOCK_TAI",
			tcSwriteDevs, kEINVAL, "a bad cycle-time ends the parse silently (W34)"),
		brBad("w35-flags", "qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" sched-entry S 01 300000 flags zz clockid CLOCK_TAI",
			tcSwriteDevs, tool1, "a bad flags value: rc 1, no message (W35)"),
		brBad("w35-unknown", "qdisc add dev d1 root handle 1: taprio bogus", tcSwriteDevs, tool1,
			"a bare \"Unknown argument\" (W35)"),
		brBad("w36-nonumtc", "qdisc add dev d1 root handle 1: taprio map 0 1 queues 1@0 sched-entry S 01 300000 clockid CLOCK_TAI",
			tcSwriteDevs, kEINVAL, "map and queues dropped with no num_tc (W36)"),
		brBad("taprio-noclock", "qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" sched-entry S 01 300000", tcSwriteDevs, kEINVAL,
			"clockid is mandatory"),
		brBad("taprio-sdu", "qdisc add dev d1 root handle 1: "+tcSwriteTaprio+" "+tcSwriteSched+" max-sdu 1500 0 clockid CLOCK_TAI",
			tcSwriteDevs, expect{RC: intp(2), Errno: "ERANGE", RefusedBy: refKernel}, "max-sdu over the MTU"),
		brBad("cbs-offload", "qdisc add dev d0 root handle 1: cbs idleslope 20000 sendslope -980000 hicredit 30 locredit -1470 offload 1",
			tcSwriteDevs, expect{RC: intp(2), Errno: "ENOTSUP", RefusedBy: refKernel}, "cbs offload on a dummy"),
		brBad("cbs-bogus", "qdisc add dev d0 root handle 1: cbs bogus", tcSwriteDevs, tool1, "cbs: unknown parameter, rc 1"),
		brBad("etf-offload", "qdisc add dev d0 root handle 1: etf clockid CLOCK_TAI offload", tcSwriteDevs,
			expect{RC: intp(2), Errno: "ENOTSUP", RefusedBy: refKernel}, "etf offload on a dummy"),
		brBad("etf-clock", "qdisc add dev d0 root handle 1: etf clockid BOGUS", tcSwriteDevs, tool1, "a bad clockid, rc 1"),
	}, verbBad)
	sp := &space{
		Name: "tcswrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  bad,
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcSwriteModules, vals)
		r.Readback = rb[vals[len(vals)-1].Name]
		return r
	}
	return sp
}

// tcSwriteWords is a write row's words, for tests.
func tcSwriteWords(r row) string { return strings.TrimPrefix(r.Cmd, "tc ") }
