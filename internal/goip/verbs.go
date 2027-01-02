package goip

import "fmt"

// verbKind is what `ip` does with a verb, as far as goip's callers care:
// list, change kernel state, or something else.
type verbKind uint8

const (
	// verbShow is the listing: show, list, lst. It is the only kind Show
	// serves.
	verbShow verbKind = iota + 1
	// verbWrite changes kernel state: add, set, delete, flush, restore, ...
	verbWrite
	// verbOther reads but is not the listing: get, save, showdump, help,
	// xstats, ... goip refuses or handles these per object.
	verbOther
)

// verb is one keyword of an object's verb chain.
type verb struct {
	name string
	kind verbKind
	// exact marks the verbs iproute2 compares with strcmp rather than
	// matches(), such as `chg`; they never abbreviate.
	exact bool
}

// matches is iproute2's test for this verb: strcmp when exact, otherwise
// matches(), which goip implements as matchesPrefix.
func (v *verb) matches(tok string) bool {
	if v.exact {
		return tok == v.name
	}
	return matchesPrefix(tok, v.name)
}

// resolveVerb is an object's do_ip* dispatch: the first verb in chain that
// tok matches, in the chain's order. The order is iproute2's and it decides
// the result — `ip link s` is `set` because do_iplink tests set before show —
// so a chain must never be sorted. ok is false when no verb matches, which
// iproute2 reports as an unknown command; goip's objects report it as
// ErrNotImplemented.
func resolveVerb(chain []verb, tok string) (v verb, ok bool) {
	if i := verbIndex(chain, tok); i >= 0 {
		return chain[i], true
	}
	return verb{}, false
}

// verbIndex is resolveVerb's position in chain, or -1.
func verbIndex(chain []verb, tok string) int {
	for i := range chain {
		if chain[i].matches(tok) {
			return i
		}
	}
	return -1
}

// showArgs resolves an object's verb for the listing: it returns the
// selectors after a show verb, or after nothing when args is empty, as every
// object lists when given no verb. Any other verb, or a token no verb
// matches, is ErrNotImplemented naming the resolved verb or the token.
func showArgs(object string, chain []verb, args []string) ([]string, error) {
	if len(args) == 0 {
		return args, nil
	}
	v, ok := resolveVerb(chain, args[0])
	switch {
	case !ok:
		return nil, fmt.Errorf("%s %q: %w", object, args[0], ErrNotImplemented)
	case v.kind != verbShow:
		return nil, fmt.Errorf("%s %q: %w", object, v.name, ErrNotImplemented)
	}
	return args[1:], nil
}

// helpVerbCst and chgVerbCst are verb words many chains share. The other
// shared words reuse address's constants (addr_write.go), which name the same
// words.
const (
	helpVerbCst = "help"
	chgVerbCst  = "chg"
)

// Chain segments shared by many objects.
var (
	showLstList  = []verb{{name: showVerbCst, kind: verbShow}, {name: lstVerbCst, kind: verbShow}, {name: listVerbCst, kind: verbShow}}
	listShowLst  = []verb{{name: listVerbCst, kind: verbShow}, {name: showVerbCst, kind: verbShow}, {name: lstVerbCst, kind: verbShow}}
	listLstShow  = []verb{{name: listVerbCst, kind: verbShow}, {name: lstVerbCst, kind: verbShow}, {name: showVerbCst, kind: verbShow}}
	helpVerb     = verb{name: helpVerbCst, kind: verbOther}
	getVerb      = verb{name: "get", kind: verbOther}
	flushVerb    = verb{name: "flush", kind: verbWrite}
	saveVerb     = verb{name: "save", kind: verbOther}
	restoreVerb  = verb{name: "restore", kind: verbWrite}
	showdumpVerb = verb{name: "showdump", kind: verbOther}
	addVerb      = verb{name: addrVerbAddCst, kind: verbWrite}
	changeVerb   = verb{name: addrVerbChangeCst, kind: verbWrite}
	chgVerb      = verb{name: chgVerbCst, kind: verbWrite, exact: true}
	replaceVerb  = verb{name: addrVerbReplaceCst, kind: verbWrite}
	deleteVerb   = verb{name: addrVerbDeleteCst, kind: verbWrite}
)

// chain concatenates verbs and segments into one chain, in argument order.
func chain(parts ...[]verb) []verb {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]verb, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// The write verbs of link, address, route, neigh and nexthop, in their
// write lookups' order (linkWriteVerbs, addrWriteVerbs, routeWriteVerbs,
// lookupNeighWriteVerb, nexthopWriteVerbs). The chains carry only the names,
// so a build without the write paths still knows a write verb when it sees
// one, and writeOps' stubs claim exactly these; TestWriteSegmentsMatchTables
// keeps the copies equal.
var (
	linkWriteSegment = []verb{
		{name: addrVerbAddCst, kind: verbWrite},
		{name: setVerbCst, kind: verbWrite},
		{name: addrVerbChangeCst, kind: verbWrite},
		{name: addrVerbReplaceCst, kind: verbWrite},
		{name: addrVerbDeleteCst, kind: verbWrite},
	}
	addrWriteSegment = []verb{
		{name: addrVerbAddCst, kind: verbWrite},
		{name: addrVerbChangeCst, kind: verbWrite},
		{name: addrVerbChgCst, kind: verbWrite, exact: true},
		{name: addrVerbReplaceCst, kind: verbWrite},
		{name: addrVerbDeleteCst, kind: verbWrite},
	}
	routeWriteSegment = []verb{
		{name: addrVerbAddCst, kind: verbWrite},
		{name: addrVerbChangeCst, kind: verbWrite},
		{name: addrVerbChgCst, kind: verbWrite, exact: true},
		{name: addrVerbReplaceCst, kind: verbWrite},
		{name: "prepend", kind: verbWrite},
		{name: "append", kind: verbWrite},
		{name: "test", kind: verbWrite},
		{name: addrVerbDeleteCst, kind: verbWrite},
	}
	neighWriteSegment   = []verb{addVerb, changeVerb, chgVerb, replaceVerb, deleteVerb}
	nexthopWriteSegment = []verb{addVerb, replaceVerb, deleteVerb}
)

// The verb chains, one per implemented object, each in its do_ip* function's
// order in iproute2 7.1.0.
var (
	// linkVerbs is do_iplink (ip/iplink.c:1515-1546).
	linkVerbs = chain(
		linkWriteSegment,
		showLstList,
		[]verb{{name: "xstats", kind: verbOther}, {name: "afstats", kind: verbOther}, {name: "property", kind: verbWrite}, helpVerb},
	)
	// addressVerbs is do_ipaddr (ip/ipaddress.c:2692-2712).
	addressVerbs = chain(
		addrWriteSegment,
		listShowLst,
		[]verb{flushVerb, saveVerb, showdumpVerb, restoreVerb, helpVerb},
	)
	// routeVerbs is do_iproute (ip/iproute.c:2422-2456).
	routeVerbs = chain(
		routeWriteSegment,
		listShowLst,
		[]verb{getVerb, flushVerb, saveVerb, restoreVerb, showdumpVerb, helpVerb},
	)
	// neighVerbs is do_ipneigh (ip/ipneigh.c:747-764).
	neighVerbs = chain(
		neighWriteSegment,
		[]verb{getVerb},
		showLstList,
		[]verb{flushVerb, helpVerb},
	)
	// ruleVerbs is do_iprule (ip/iprule.c:1240-1254). Its order decides
	// the abbreviations:
	//
	//	l    -> list, because no earlier verb starts with 'l'
	//	s    -> show, because "save" comes after the list group
	//	sa   -> save, which is NOT show, since "sa" is not a prefix of "show"
	//	ls   -> lst, the only verb "ls" matches
	//
	// rule tests "lst" second and "show" third, where route tests "show"
	// second. Neither order changes what those four resolve to, so testing
	// abbreviations alone would not catch a wrongly transcribed order;
	// TestVerbChains compares every chain with its transcription instead.
	ruleVerbs = chain(
		listLstShow,
		[]verb{saveVerb, restoreVerb, addVerb, deleteVerb, flushVerb, helpVerb},
	)
	// ntableVerbs is do_ipntable (ip/ipntable.c:688-697). Unlike address,
	// route and neigh, ntable matches `chg` with matches(), not strcmp.
	ntableVerbs = chain(
		[]verb{changeVerb, {name: chgVerbCst, kind: verbWrite}},
		showLstList,
		[]verb{helpVerb},
	)
	// netconfVerbs is do_ipnetconf (ip/ipnetconf.c:236-240).
	netconfVerbs = chain(showLstList, []verb{helpVerb})
	// nexthopVerbs is do_ipnh (ip/ipnexthop.c:1442-1465).
	nexthopVerbs = chain(
		nexthopWriteSegment,
		listShowLst,
		[]verb{getVerb, flushVerb, {name: "bucket", kind: verbOther}, helpVerb},
	)
	// statsVerbs is do_ipstats (ip/ipstats.c:1321-1330): strcmp throughout,
	// so no stats verb abbreviates.
	statsVerbs = []verb{
		{name: helpVerbCst, kind: verbOther, exact: true},
		{name: showVerbCst, kind: verbShow, exact: true},
		{name: setVerbCst, kind: verbWrite, exact: true},
	}
	// addrLabelVerbs is do_ipaddrlabel (ip/ipaddrlabel.c:248-258).
	addrLabelVerbs = chain(listLstShow, []verb{addVerb, deleteVerb, flushVerb, helpVerb})
	// vrfVerbs is do_ipvrf (ip/ipvrf.c:633-647). identify and pids read
	// /proc and the cgroup tree and exec runs a command: no listing.
	vrfVerbs = chain(
		[]verb{{name: identifyVerbCst, kind: verbOther}, {name: pidsVerbCst, kind: verbOther}, {name: execVerbCst, kind: verbWrite}},
		showLstList,
		[]verb{helpVerb},
	)
)

// The chains of the objects with a do_* of their own and no write table,
// transcribed from iproute2 7.2.0, whose dispatch of these objects is
// 7.1.0's. A word that opens a second level (xfrm's state, mptcp's
// endpoint) is verbOther: no listing is served below it.
var (
	setVerb     = verb{name: setVerbCst, kind: verbWrite}
	monitorVerb = verb{name: monitorVerbCst, kind: verbOther}
	// l2tpVerbs is do_ipl2tp (ip/ipl2tp.c:824-844).
	l2tpVerbs = chain([]verb{helpVerb, addVerb, deleteVerb}, showLstList)
	// tunnelVerbs is do_iptunnel (ip/iptunnel.c:570-588 at v7.2.0); the
	// writes are ioctls goip does not make. do_ip6tunnel's chain is this
	// one without prl and 6rd.
	tunnelVerbs = chain([]verb{addVerb, changeVerb, deleteVerb}, showLstList,
		[]verb{{name: "prl", kind: verbWrite}, {name: "6rd", kind: verbWrite}, helpVerb})
	// tuntapVerbs is do_iptuntap (ip/iptuntap.c:453-466).
	tuntapVerbs = chain([]verb{addVerb, deleteVerb}, showLstList, []verb{helpVerb})
	// fouVerbs is do_ipfou (ip/ipfou.c:329-350): show alone lists.
	fouVerbs = []verb{helpVerb, addVerb, deleteVerb, {name: showVerbCst, kind: verbShow}}
	// ilaVerbs is do_ipila (ip/ipila.c:288-311).
	ilaVerbs = chain([]verb{helpVerb, addVerb, deleteVerb}, showLstList)
	// macsecVerbs is do_ipmacsec (ip/ipmacsec.c:1188-1214): show alone
	// lists.
	macsecVerbs = []verb{helpVerb, {name: showVerbCst, kind: verbShow}, addVerb, setVerb, deleteVerb,
		{name: "offload", kind: verbWrite}}
	// tcpMetricsVerbs is do_tcp_metrics's cmds[] (ip/tcp_metrics.c:52-59),
	// then help.
	tcpMetricsVerbs = chain(listLstShow, []verb{deleteVerb, {name: "remove", kind: verbWrite}, flushVerb, helpVerb})
	// tokenVerbs is do_iptoken (ip/iptoken.c:180-202).
	tokenVerbs = chain(listLstShow, []verb{setVerb, addVerb, deleteVerb, getVerb, helpVerb})
	// mrouteVerbs is do_multiroute (ip/ipmroute.c:314-326).
	mrouteVerbs = chain(listShowLst, []verb{helpVerb})
	// netnsVerbs is do_netns (ip/ipnetns.c:1058-1115). Its listing is the
	// names under NETNS_RUN_DIR, the host's and not the kernel's, so Show does
	// not serve it: list, show and lst are verbOther, and list-id is.
	netnsVerbs = []verb{
		{name: listVerbCst, kind: verbOther}, {name: showVerbCst, kind: verbOther}, {name: lstVerbCst, kind: verbOther},
		{name: netnsListIDVerbCst, kind: verbShow}, helpVerb, addVerb, setVerb, deleteVerb,
		{name: identifyVerbCst, kind: verbOther}, {name: pidsVerbCst, kind: verbOther},
		{name: netnsCookieVerbCst, kind: verbOther, exact: true}, {name: execVerbCst, kind: verbWrite},
		monitorVerb, {name: "attach", kind: verbWrite},
	}
	// srVerbs is do_seg6 (ip/ipseg6.c:205-249).
	srVerbs = []verb{helpVerb, {name: "hmac", kind: verbOther}, {name: "tunsrc", kind: verbOther}}
	// mptcpVerbs is do_mptcp (ip/ipmptcp.c:621-680).
	mptcpVerbs = []verb{helpVerb, {name: "endpoint", kind: verbOther}, {name: "limits", kind: verbOther}, monitorVerb}
	// ioamVerbs is do_ioam6 (ip/ipioam6.c:269-408): strcmp throughout.
	ioamVerbs = []verb{
		{name: helpVerbCst, kind: verbOther, exact: true}, {name: "namespace", kind: verbOther, exact: true},
		{name: "schema", kind: verbOther, exact: true}, {name: monitorVerb.name, kind: verbOther, exact: true},
	}
	// xfrmVerbs is do_xfrm (ip/ipxfrm.c:1554-1574).
	xfrmVerbs = []verb{
		{name: "state", kind: verbOther}, {name: "sa", kind: verbOther}, {name: "policy", kind: verbOther},
		monitorVerb, helpVerb,
	}
)
