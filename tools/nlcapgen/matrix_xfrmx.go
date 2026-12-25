package main

// The xfrm write forms W5's xfrmobj family left out (workbench breadth
// W16). A named family, as in matrix_fibx.go. Each row pins a lead of the
// W16 bug-class sweep (XW1-XW5), written up as X30-X34 in the "W16: write
// paths" section of docs/netlink/upstream/iproute2-xfrm-objects.md, and
// state-update-mark is kernel-xfrm-state-update-drops-fields.md (KX1).
// iproute2's side is ip/xfrm_state.c xfrm_state_modify and
// xfrm_state_allocspi and ip/xfrm_policy.c xfrm_policy_modify; the
// kernel's is net/xfrm/xfrm_user.c verify_newpolicy_info and
// net/xfrm/xfrm_state.c xfrm_alloc_spi and xfrm_state_update.
//
// The fixture is xfrmobj's: each row runs in its own namespace, whose SAD
// and SPD start empty, with xfrmobj's SA (xfESP) or policy (xfPol) as the
// pre step where a row needs one. Rows about what the kernel kept write
// values that differ from the defaults (if_id 0, tfcpad 0, index the
// kernel's own), so the readback tells applied from dropped.

// xfrmxFamily: the W16 xfrm write leads.
func xfrmxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	ip255 := expect{RC: intp(255), RefusedBy: refIproute2}
	states := readback{Name: "states", Cmd: "ip xfrm state list", Proto: "xfrm"}
	pols := readback{Name: "policies", Cmd: "ip xfrm policy list", Proto: "xfrm"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		row := mrtRow("xfrmx", id, desc, cmd, pre, exp, rb...)
		row.Proto, row.Modules = "xfrm", []string{"xfrm_user", "esp4", "esp6", "ah4", "ah6"}
		return row
	}
	sa := func(spi, more string) string {
		return "ip xfrm state add " + xfSD + " proto esp spi " + spi + " " + more + " " + xfEnc
	}
	pol := func(more string) string {
		return "ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 " + more
	}
	const alloc = "ip xfrm state allocspi " + xfSD + " proto esp"
	const saMark = "ip xfrm state add " + xfSD + " proto esp spi 0x100 reqid 1 mode tunnel mark 7 mask 0xff " + xfEnc
	return []row{
		// XW1: an unknown policy word after the selector is reported as a duplicate.
		r("xw1-policy-unknown-word", `negative: an unknown word after the selector is ip's duparg("unknown") (XW1)`,
			pol("dir out frob"), nil, ip255),
		r("xw1-policy-dir-twice", "negative: dir given twice is ip's duparg, the message XW1 borrows (XW1)",
			pol("dir out dir in"), nil, ip255),
		// XW2: the high replay words outside the ESN branch.
		r("xw2-seq-hi-no-esn", "corner: replay-seq-hi without esn is parsed and not sent (XW2)",
			sa("0x140", "replay-seq-hi 5"), nil, ok, states),
		r("xw2-oseq-hi-no-esn", "corner: replay-oseq-hi without esn is parsed and not sent (XW2)",
			sa("0x141", "replay-oseq-hi 5"), nil, ok, states),
		r("xw2-seq-hi-esn", "positive: replay-seq-hi with esn and a 64 window goes in REPLAY_ESN_VAL (XW2)",
			sa("0x142", "flag esn replay-window 64 replay-seq-hi 5"), nil, ok, states),
		r("xw2-seq-no-esn", "positive: replay-seq without esn goes in REPLAY_VAL (XW2)",
			sa("0x143", "replay-seq 5"), nil, ok, states),
		// XW3: no duparg on most state words.
		r("xw3-if-id-dup", "corner: if_id 1 if_id 2 keeps the last, with no duparg (XW3)",
			sa("0x150", "if_id 1 if_id 2"), nil, ok, states),
		r("xw3-tfcpad-dup", "corner: tfcpad 16 tfcpad 32 keeps the last; TFC padding needs tunnel mode (XW3)",
			sa("0x151", "mode tunnel tfcpad 16 tfcpad 32"), nil, ok, states),
		r("xw3-reqid-dup", "corner: reqid 1 reqid 2 keeps the last (XW3)",
			sa("0x152", "reqid 1 reqid 2"), nil, ok, states),
		r("xw3-coa-dup", "negative: coa given twice is ip's duparg, the check the others lack (XW3)",
			sa("0x153", "coa 10.0.0.1 coa 10.0.0.2"), nil, ip255),
		// XW4: allocspi's range.
		r("xw4-allocspi-min-gt-max", "negative: allocspi min above max is refused by ip before sending (XW4)",
			alloc+" min 0x300 max 0x200", nil, expect{RC: intp(1), RefusedBy: refIproute2}),
		r("xw4-allocspi-min-eq-max", "boundary: allocspi min equal to max takes that spi (XW4)",
			alloc+" min 0x300 max 0x300", nil, ok, states),
		// XW5: a policy index chosen by the caller.
		r("xw5-index-wrong-dir", "negative: an out policy with index 8, whose low bits say in (XW5)",
			pol("dir out index 8"), nil, expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("xw5-index-right-dir", "boundary: an out policy with index 9, whose low bits say out, keeps it (XW5)",
			pol("dir out index 9"), nil, ok, pols),
		// Write shapes xfrmobj lacks.
		r("state-update-mark", "positive: update an SA that has a mark",
			"ip xfrm state update "+xfSD+" proto esp spi 0x100 reqid 2 mode tunnel mark 7 mask 0xff "+xfEnc,
			[]string{saMark}, ok, states),
		r("policy-update-block", "positive: update a policy to action block",
			"ip xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out action block",
			[]string{xfPol}, ok, pols),
		r("state-deleteall", "positive: deleteall with no filter", "ip xfrm state deleteall", []string{xfESP}, ok, states),
		r("policy-deleteall-dir", "positive: policy deleteall dir out", "ip xfrm policy deleteall dir out",
			[]string{xfPol}, ok, pols),
	}
}
