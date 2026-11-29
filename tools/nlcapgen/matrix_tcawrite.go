package main

import (
	"slices"
	"strings"
)

// The AQM write space (gotc 19C): `tc qdisc add|change|replace|delete` of
// increment 16's thirteen kinds (red, gred, choke, sfb, codel, pie,
// fq_pie, hhf, cake, cake_mq, dualpi2, plug, skbprio), in one corpus
// directory, ws/tcawrite.
//
// tc's side is each kind's parse_qopt in tc/q_<kind>.c, with tc_red.c's
// eval functions, at v7.2.0, through 17's tc_qdisc_modify. The kernel's
// side is each net/sched/sch_<kind>.c init and change; every one of the
// thirteen has a change op, so change and replace succeed.
//
// Each write is the captured command, its setup in Pre, and a readback
// (`tc -d qdisc show`) records what the kernel kept. The rows pin the
// plan's leads (docs/netlink/upstream/iproute2-tc-write.md, W42-W60):
// gred's narrowed prio (W42), red's probability 1 (W43), choke's 32-bit
// thresholds (W44), gred's default checked against a later vqs (W45) and
// its dropped ecn (W46), cake's rtt 0 (W47), autorate order (W48),
// accumulated overhead (W49), duplicate preset (W50) and unsendable zeros
// (W51), dualpi2's nan alpha (W52), wrapped rtt_max (W53), step_thresh
// units (W54) and bare percent (W55), red's 3*avpkt (W56) and unchecked
// limit (W57), choke's avpkt 0 (W58), sfb's wraps and missing help (W59),
// plug's kept limit (W60), cake's message ending in a literal backslash-n
// (W62) and its overhead narrowed from a long before the range check
// (W63). None of the leads crashes tc or overruns its memory, so every one
// has a capture.
//
// cake_mq needs a multiqueue device: d1 has 4 tx queues. Writes are plain
// only. Determinism: explicit handles, fixed MACs, no packets.

// tcAwriteDevs are the dummies every row has: d0 with one queue, d1 with 4.
var tcAwriteDevs = []string{tcDummies("d0", "d1/4")}

// tcAwritePre is the dummies plus setup lines.
func tcAwritePre(lines ...string) []string {
	return append(append([]string{}, tcAwriteDevs...), lines...)
}

// tcAwriteRed is red's common head, the tcaqm fixture's.
const tcAwriteRed = "red limit 400000 min 30000 max 90000 avpkt 1000 burst 55 bandwidth 10Mbit"

// tcAwriteGredSetup is gred's setup: four VQs, default 0.
const tcAwriteGredSetup = "gred setup vqs 4 default 0"

// tcAwriteGredVQ is a per-DP gred change body.
const tcAwriteGredVQ = "gred limit 60KB min 15KB max 45KB avpkt 1000 burst 20 bandwidth 10Mbit"

// tcAwriteQdisc is one kind's add bodies (after "root handle 1:") on its
// device; the last body is the change and replace body.
type tcAwriteQdisc struct {
	name string
	dev  string
	body []string
}

// tcAwriteKinds are each kind's add bodies, each documented option at
// least once.
var tcAwriteKinds = []tcAwriteQdisc{
	{"red", "d0", []string{
		tcAwriteRed,
		tcAwriteRed + " probability 0.02 ecn harddrop",
		tcAwriteRed + " adaptive nodrop ecn",
		tcAwriteRed + " qevent early_drop block 10 qevent mark block 11 ecn",
		"red limit 1M min 100k max 300k avpkt 1500",
	}},
	{"gred", "d0", []string{
		tcAwriteGredSetup,
		"gred setup vqs 8 default 7 grio",
		"gred setup DPs 2 default 1 limit 100KB ecn harddrop",
	}},
	{"choke", "d0", []string{
		"choke limit 1000 bandwidth 10Mbit",
		"choke limit 1000 bandwidth 10Mbit ecn min 100 max 300 burst 200",
		"choke limit 2000 bandwidth 100Mbit avpkt 1500 probability 0.05",
	}},
	{"sfb", "d0", []string{
		"sfb",
		"sfb rehash 600000 db 60000 limit 100 max 25 target 20 increment 0.0005 decrement 0.00005",
		"sfb penalty_rate 10 penalty_burst 20",
	}},
	{"codel", "d0", []string{
		"codel",
		"codel limit 500 target 4ms interval 50ms ecn ce_threshold 2ms",
		"codel noecn limit 1000",
	}},
	{"pie", "d0", []string{
		"pie",
		"pie limit 500 target 10ms tupdate 20ms alpha 2 beta 20 bytemode ecn dq_rate_estimator",
		"pie noecn nobytemode no_dq_rate_estimator",
	}},
	{"fq_pie", "d0", []string{
		"fq_pie",
		"fq_pie limit 2048 flows 256 quantum 1514 memory_limit 16Mb ecn_prob 20 ecn bytemode dq_rate_estimator",
		"fq_pie target 10ms tupdate 30ms alpha 4 beta 30 noecn",
	}},
	{"hhf", "d0", []string{
		"hhf",
		"hhf limit 500 quantum 1514 hh_limit 1024 reset_timeout 50ms admit_bytes 65536 evict_timeout 500ms non_hh_weight 4",
	}},
	{"cake", "d0", []string{
		"cake",
		"cake bandwidth 100Mbit diffserv4 dual-srchost nat wash ingress ack-filter rtt 20ms atm overhead 44 mpu 64 memlimit 4Mb fwmark 0xff no-split-gso",
		"cake autorate-ingress diffserv8 dual-dsthost ack-filter-aggressive",
		"cake besteffort flowblind unlimited",
		"cake bandwidth 10Mbit precedence triple-isolate docsis",
		"cake diffserv3 srchost nonat nowash egress no-ack-filter split-gso",
		"cake diffserv dsthost hosts ptm bridged-ptm",
		"cake flows noatm pppoe-ptm conservative",
		"cake ipoa-vcmux",
		"cake pppoa-llc via-ethernet",
		"cake bridged-llcsnap ether-vlan",
		"cake raw",
		"cake ethernet",
		"cake datacentre", "cake lan", "cake metro", "cake regional",
		"cake internet", "cake oceanic", "cake satellite", "cake interplanetary",
		"cake bandwidth 20Mbit diffserv4",
	}},
	{"cake_mq", "d1", []string{
		"cake_mq",
		"cake_mq bandwidth 100Mbit",
		"cake_mq diffserv4 triple-isolate rtt 50ms",
	}},
	{"dualpi2", "d0", []string{
		"dualpi2",
		"dualpi2 limit 5000 memlimit 4000000 step_thresh 10 drop_on_overload drop_enqueue any_ect no_split_gso classic_protection 20",
		"dualpi2 step_thresh 1ms max_rtt 50ms typical_rtt 10ms",
		"dualpi2 target 20ms tupdate 16ms alpha 0.16 beta 3.2 coupling_factor 2 l4s_ect split_gso",
		"dualpi2 step_thresh 30p min_qlen_step 2 overflow drop_dequeue",
	}},
	{"plug", "d0", []string{
		"plug limit 1000",
		"plug block",
		"plug release",
		"plug release_indefinite",
	}},
	{"skbprio", "d0", []string{"skbprio", "skbprio limit 100"}},
}

// tcawriteSpace: the qdisc writes of the increment-16 kinds.
func tcawriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, name, dev, words string, pre []string) {
		val := bc(kind, name, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{{Name: "dump", Cmd: "tc -d qdisc show dev " + dev}}
	}
	for _, k := range tcAwriteKinds {
		root := "dev " + k.dev + " root handle 1: "
		for i, body := range k.body {
			add(brPos, k.name+tcAwriteIdx(i), k.dev, "qdisc add "+root+body, tcAwriteDevs)
		}
		pre := tcAwritePre("tc qdisc add " + root + k.body[0])
		last := k.body[len(k.body)-1]
		if k.name == "gred" {
			// gred's change is a per-DP body on its setup.
			last = tcAwriteGredVQ + " vq 1 prio 2 probability 0.1"
		}
		for _, verb := range []string{"change", "replace"} {
			add(brPos, k.name+"-"+verb, k.dev, "qdisc "+verb+" "+root+last, pre)
		}
		add(brPos, k.name+"-delete", k.dev, "qdisc delete dev "+k.dev+" root", pre)
	}
	gredPre := tcAwritePre("tc qdisc add dev d0 root handle 1: " + tcAwriteGredSetup)
	gredChange := "qdisc change dev d0 root handle 1: "
	add(brPos, "gred-vq0", "d0", gredChange+tcAwriteGredVQ+" vq 0 prio 1 probability 0.02 ecn", gredPre)
	add(brPos, "gred-vq3", "d0", gredChange+tcAwriteGredVQ+" DP 3 harddrop", gredPre)
	// The plan's leads.
	add(brBoundary, "w42-prio", "d0", gredChange+tcAwriteGredVQ+" vq 1 prio 300", gredPre)
	add(brCorner, "w42-prioabc", "d0", gredChange+tcAwriteGredVQ+" vq 1 prio abc", gredPre)
	add(brBoundary, "w43-red", "d0", "qdisc add dev d0 root handle 1: "+tcAwriteRed+" probability 1", tcAwriteDevs)
	add(brBoundary, "w43-choke", "d0", "qdisc add dev d0 root handle 1: choke limit 1000 bandwidth 10Mbit probability 1", tcAwriteDevs)
	add(brCorner, "w46-ecn", "d0", "qdisc add dev d0 root handle 1: gred ecn setup vqs 4 default 0", tcAwriteDevs)
	add(brCorner, "w47-rtt0", "d0", "qdisc add dev d0 root handle 1: cake rtt 0", tcAwriteDevs)
	add(brCorner, "w47-rtt10us", "d0", "qdisc add dev d0 root handle 1: cake rtt 10us", tcAwriteDevs)
	add(brCorner, "w48-auto-bw", "d0", "qdisc add dev d0 root handle 1: cake autorate-ingress bandwidth 10Mbit", tcAwriteDevs)
	add(brCorner, "w48-bw-auto", "d0", "qdisc add dev d0 root handle 1: cake bandwidth 10Mbit autorate-ingress", tcAwriteDevs)
	add(brCorner, "w48-bw0", "d0", "qdisc add dev d0 root handle 1: cake bandwidth 0", tcAwriteDevs)
	add(brCorner, "w49-vlan2", "d0", "qdisc add dev d0 root handle 1: cake ether-vlan ether-vlan", tcAwriteDevs)
	add(brCorner, "w49-eth-oh", "d0", "qdisc add dev d0 root handle 1: cake ethernet overhead 10", tcAwriteDevs)
	add(brCorner, "w49-oh-eth", "d0", "qdisc add dev d0 root handle 1: cake overhead 10 ethernet", tcAwriteDevs)
	add(brCorner, "w49-raw-eth", "d0", "qdisc add dev d0 root handle 1: cake raw ethernet", tcAwriteDevs)
	add(brCorner, "w50-rtt-lan", "d0", "qdisc add dev d0 root handle 1: cake rtt 10ms lan", tcAwriteDevs)
	add(brCorner, "w51-mpu0", "d0", "qdisc add dev d0 root handle 1: cake ethernet mpu 0", tcAwriteDevs)
	add(brCorner, "w51-fwmark0", "d0", "qdisc add dev d0 root handle 1: cake fwmark 0 memlimit 0", tcAwriteDevs)
	add(brCorner, "w54-us", "d0", "qdisc add dev d0 root handle 1: dualpi2 step_thresh 10", tcAwriteDevs)
	add(brCorner, "w54-pkts", "d0", "qdisc add dev d0 root handle 1: dualpi2 step_thresh 10p", tcAwriteDevs)
	add(brCorner, "w54-zero", "d0", "qdisc add dev d0 root handle 1: dualpi2 step_thresh 0", tcAwriteDevs)
	add(brCorner, "w55-pct", "d0", "qdisc add dev d0 root handle 1: dualpi2 classic_protection %", tcAwriteDevs)
	add(brBoundary, "w57-limit", "d0", "qdisc add dev d0 root handle 1: red limit 10000 min 30000 max 90000 avpkt 1000", tcAwriteDevs)
	add(brBoundary, "w57-minmax", "d0", "qdisc add dev d0 root handle 1: red limit 400000 min 90000 max 90000 avpkt 1000", tcAwriteDevs)
	add(brBoundary, "w59-target", "d0", "qdisc add dev d0 root handle 1: sfb target 1000000000", tcAwriteDevs)
	add(brBoundary, "w63-wrap", "d0", "qdisc add dev d0 root handle 1: cake overhead 4294967296", tcAwriteDevs)
	add(brCorner, "w60-limit", "d0", "qdisc add dev d0 root handle 1: plug limit 100 block", tcAwriteDevs)
	add(brCorner, "zero-codel", "d0", "qdisc add dev d0 root handle 1: codel limit 0 target 0 interval 0", tcAwriteDevs)
	add(brCorner, "zero-red", "d0", "qdisc add dev d0 root handle 1: red limit 400000 avpkt 1000 burst 0 min 0 max 0 bandwidth 0", tcAwriteDevs)
	add(brBoundary, "w10-codel", "d0", "qdisc add dev d0 root handle 1: codel target 5000s", tcAwriteDevs)
	// A batch: a gred setup and two DPs.
	cmds = append(cmds,
		bb(brPos, "batch", "gred", "", false, batchFile(
			"qdisc add dev d0 root handle 1: "+tcAwriteGredSetup,
			gredChange+tcAwriteGredVQ+" vq 0 prio 1",
			gredChange+tcAwriteGredVQ+" vq 1 prio 2"), tcAwriteDevs),
	)
	rb[cmds[len(cmds)-1].Name] = []readback{{Name: "dump", Cmd: "tc -d qdisc show dev d0"}}

	tool1 := expect{RC: intp(1), RefusedBy: refIproute2}
	exit255 := expect{RC: intp(255), RefusedBy: refIproute2}
	kEINVAL := expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}
	addRoot := "qdisc add dev d0 root handle 1: "
	bad := []badValue{
		brBad("w45-default", addRoot+"gred setup vqs 4 default 3 vqs 2", tcAwriteDevs, kEINVAL,
			"default is checked against the vqs before it: DPs 2, def_DP 3 sent, the kernel's EINVAL (W45)"),
		brBad("w46-limit", addRoot+"gred limit 1k setup vqs 4 default 0", tcAwriteDevs, tool1,
			"a per-DP word before setup: Illegal \"setup\", rc 1 (W46's contrast)"),
		brBad("gred-nosetup", addRoot+tcAwriteGredVQ+" vq 0", tcAwriteDevs, kEINVAL,
			"a per-DP add with no setup"),
		brBad("gred-dp16", gredChange+tcAwriteGredVQ+" vq 16", gredPre, tool1, "a DP past the table"),
		brBad("w50-preset2", addRoot+"cake lan metro", tcAwriteDevs, exit255,
			"a second preset is duparg: rc 255 (W50)"),
		brBad("cake-oh300", addRoot+"cake overhead 300", tcAwriteDevs, tool1,
			"overhead past 256: the message ends in a literal backslash-n, rc 1 (W62; W49's explicit cap)"),
		brBad("cake-mpu300", addRoot+"cake mpu 300", tcAwriteDevs, tool1, "mpu past 256, rc 1"),
		brBad("cake-bogus", addRoot+"cake bogus", tcAwriteDevs, tool1, "cake usage, rc 1"),
		brBad("w53-rtt", addRoot+"dualpi2 typical_rtt 2147.483648s", tcAwriteDevs, tool1,
			"rtt_max wraps to 0: beta overflows, rc 1 (W53)"),
		brBad("w52-nan", addRoot+"dualpi2 alpha nan", tcAwriteDevs,
			expect{RC: intp(2), Errno: "ERANGE", RefusedBy: refKernel},
			"nan passes tc's range check and is sent as (u32)(nan*256): the kernel's integer out of range (W52)"),
		brBad("w44-choke", addRoot+"choke limit 2000000 bandwidth 10Mbit min 1500000 max 1600000 avpkt 3000", tcAwriteDevs, tool1,
			"min*avpkt and max*avpkt wrap in 32 bits: failed to calculate probability, rc 1 (W44)"),
		brBad("w56-burst", addRoot+"red limit 4000000000 min 1M max 3M avpkt 1431655766", tcAwriteDevs, tool1,
			"3*avpkt wraps to 2: failed to calculate EWMA constant, rc 1 (W56)"),
		brBad("dpi-coupling", addRoot+"dualpi2 coupling_factor 256", tcAwriteDevs, tool1, "coupling_factor past 255, rc 1"),
		brBad("dpi-alphainf", addRoot+"dualpi2 alpha inf", tcAwriteDevs, tool1, "inf fails the range check, rc 1 (W52's contrast)"),
		brBad("w58-avpkt0", addRoot+"choke limit 1000 bandwidth 10Mbit avpkt 0", tcAwriteDevs, tool1,
			"avpkt 0: EWMA is NaN, rc 1 (W58)"),
		brBad("choke-limit", addRoot+"choke limit 100 bandwidth 10Mbit min 100 max 300", tcAwriteDevs, tool1,
			"choke checks limit < max, rc 1 (W57's contrast)"),
		brBad("red-noavpkt", addRoot+"red limit 400000 min 30000 max 90000", tcAwriteDevs, tool1,
			"red needs avpkt, rc 1"),
		brBad("red-prob0", addRoot+tcAwriteRed+" probability 0", tcAwriteDevs, tool1,
			"probability 0 fails eval_P, rc 1 (W43's contrast)"),
		brBad("w16-red", addRoot+"red limit 400000 min 30000 max 90000 avpkt 1000 bandwidth 40gbit", tcAwriteDevs, tool1,
			"red's bandwidth is 32-bit (W16)"),
		brBad("w9-red", addRoot+"red limit 400000 min 30000 max 90000 avpkt 1000 bandwidth 10%", tcAwriteDevs, tool1,
			"a percent rate on a dummy with no speed (W9)"),
		brBad("w59-help", addRoot+"sfb help", tcAwriteDevs, tool1, "sfb has no help: What is \"help\", rc 1 (W59)"),
		brBad("fqpie-ecnprob", addRoot+"fq_pie ecn_prob 100", tcAwriteDevs, tool1, "ecn_prob must be < 100, rc 1"),
		brBad("pie-alpha", addRoot+"pie alpha 100", tcAwriteDevs, tool1, "alpha past its bound, rc 1"),
		brBad("codel-bogus", addRoot+"codel bogus", tcAwriteDevs, tool1, "codel usage, rc 1"),
		brBad("hhf-bogus", addRoot+"hhf bogus", tcAwriteDevs, tool1, "hhf usage, rc 1"),
		brBad("plug-bogus", addRoot+"plug bogus", tcAwriteDevs, tool1, "plug usage, rc 1"),
		brBad("skbprio-limit", addRoot+"skbprio limit zz", tcAwriteDevs, tool1, "Illegal \"limit\", rc 1"),
		brBad("red-nextarg", addRoot+"red limit", tcAwriteDevs, exit255, "NEXT_ARG with no value: rc 255"),
	}
	sp := &space{
		Name: "tcawrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcAqmModules, vals)
		r.Readback = rb[vals[len(vals)-1].Name]
		return r
	}
	return sp
}

// tcAwriteIdx is a body's index as a fix-name suffix: 0-9, then a-z.
func tcAwriteIdx(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return string(rune('a' + i - 10))
}

// tcAwriteWords is a write row's words, for tests.
func tcAwriteWords(r row) string { return strings.TrimPrefix(r.Cmd, "tc ") }
