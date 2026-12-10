package goip

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// ruleShowVerbs are the three spellings do_iprule accepts for the listing
// (ip/iprule.c:1240-1243), in its order, which is what decides the
// abbreviations:
//
//	l    -> list, because no earlier verb starts with 'l'
//	s    -> show, because "save" comes after the list group
//	sa   -> save, which is NOT show, since "sa" is not a prefix of "show"
//	ls   -> lst, the only verb "ls" matches
//
// Note the order differs from do_iproute's: rule tests "lst" SECOND and
// "show" third, where route tests "show" second. Neither order changes what
// any of these four abbreviations resolves to, which is worth knowing because
// it means transcribing the wrong order would not be caught by testing them.
var ruleShowVerbs = []string{listVerbCst, lstVerbCst, showVerbCst}

const (
	// ruleUsageCst is usage's text (ip/iprule.c:39-62), without the final
	// newline goip's error line adds. `ip mrule help` prints it too, `ip
	// rule` and all (MU3 in docs/netlink/upstream/iproute2-mroute-mrule.md).
	ruleUsageCst = "Usage: ip rule { add | del } SELECTOR ACTION\n" +
		"       ip rule { flush | save | restore }\n" +
		"       ip rule [ list [ SELECTOR ]]\n" +
		"SELECTOR := [ not ] [ from PREFIX ] [ to PREFIX ] [ tos TOS ]\n" +
		"            [ fwmark FWMARK[/MASK] ]\n" +
		"            [ iif STRING ] [ oif STRING ] [ pref NUMBER ] [ l3mdev ]\n" +
		"            [ uidrange NUMBER-NUMBER ]\n" +
		"            [ ipproto PROTOCOL ]\n" +
		"            [ sport [ NUMBER[/MASK] | NUMBER-NUMBER ]\n" +
		"            [ dport [ NUMBER[/MASK] | NUMBER-NUMBER ] ]\n" +
		"            [ dscp DSCP[/MASK] ] [ flowlabel FLOWLABEL[/MASK] ]\n" +
		"ACTION := [ table TABLE_ID ]\n" +
		"          [ protocol PROTO ]\n" +
		"          [ nat ADDRESS ]\n" +
		"          [ realms [SRCREALM/]DSTREALM ]\n" +
		"          [ goto NUMBER ]\n" +
		"          SUPPRESSOR\n" +
		"SUPPRESSOR := [ suppress_prefixlength NUMBER ]\n" +
		"              [ suppress_ifgroup DEVGROUP ]\n" +
		"TABLE_ID := [ local | main | default | NUMBER ]"
	ruleHelpVerbCst = "help"
	ruleTableKeyCst = "table"
)

var (
	// ErrRuleUsage is a refusal iprule.c ends with exit(-1), 255: usage,
	// an unknown command, invarg and, in NEXT_ARG, incomplete_command. A
	// bad `from` or `to` is not one: get_prefix exits 1 itself
	// (lib/utils.c:779-795), so those stay ErrInvalidArgument.
	ErrRuleUsage = errors.New("rule")
	// ErrRuleInval is iprule_modify's -EINVAL for an l3mdev rule given a
	// table (ip/iprule.c:1213-1217), which do_cmd negates to 22.
	ErrRuleInval = errors.New("rule inval")
)

// ruleUsage is usage(): its text, exit 255.
func ruleUsage() error {
	return fmt.Errorf("%w: %s", ErrRuleUsage, ruleUsageCst)
}

// ruleUsageErr marks err, an invarg or incomplete_command, as exit 255.
func ruleUsageErr(err error) error {
	return fmt.Errorf("%w: %w", ErrRuleUsage, err)
}

// ruleInvarg is invarg, which exits -1.
func ruleInvarg(msg, arg string) error {
	return ruleUsageErr(invargErr(msg, arg))
}

// ruleNextArg is NEXT_ARG, whose incomplete_command exits -1.
func ruleNextArg(args []string, i int) (int, error) {
	i, err := nextArg(args, i)
	if err != nil {
		return i, ruleUsageErr(err)
	}
	return i, nil
}

// runRule is do_iprule (ip/iprule.c:1236-1260): the verbs by matches(), in
// its order, so `s` is show, `sa` save, `d` delete, `f` flush and `h`
// help. `ip mrule` is the same function with a multicast family
// (runMrule).
func runRule(c *runCtx, args []string) error {
	// A bare `ip rule` is a list (ip/iprule.c:1238-1239), like `ip route`.
	if len(args) == 0 {
		return ruleShow(c, ruleFilter{})
	}
	verb, rest := args[0], args[1:]
	switch {
	case matchesAny(verb, ruleShowVerbs):
		f, err := parseRuleShowArgs(rest)
		if err != nil {
			return err
		}
		return ruleShow(c, f)
	case matchesPrefix(verb, routeSaveVerbCst):
		return ruleSave(c, rest)
	case matchesPrefix(verb, routeRestoreVerbCst):
		return writeOps.ruleRestore(c, rest)
	case matchesPrefix(verb, ruleAddVerbCst):
		return writeOps.ruleModify(c, unix.RTM_NEWRULE, rest)
	case matchesPrefix(verb, ruleDeleteVerbCst):
		return writeOps.ruleModify(c, unix.RTM_DELRULE, rest)
	case matchesPrefix(verb, routeFlushVerbCst):
		return writeOps.ruleFlush(c, rest)
	case matchesPrefix(verb, ruleHelpVerbCst):
		return ruleUsage()
	}
	// ip/iprule.c:1256-1258: the message, then exit(-1).
	return fmt.Errorf("%w: Command %q is unknown, try \"ip rule help\"", ErrRuleUsage, verb)
}

// ruleFilter is the part of iprule_list_flush_or_save's `filter` goip
// reads: the table, frh_get_table's id, 0 for none.
type ruleFilter struct {
	tb uint32
}

// keep is filter_nlmsg's table test (ip/iprule.c:272-274), the only one a
// ruleFilter holds.
func (f ruleFilter) keep(ri *xtcpnl.RuleInfo) bool {
	return f.tb == 0 || f.tb == ri.Table
}

// parseRuleShowArgs is iprule_list_flush_or_save's argument loop for the
// one selector goip implements, `table` (or `lookup`), and rejects the
// rest.
//
// The selectors are not request bytes: the loop parses them into `filter`
// and filter_nlmsg applies them to REPLIES (ip/iprule.c:98-276), while the
// dump request stays the same 28 bytes — the kernel will not even accept an
// attribute on it (net/core/fib_rules.c:1278-1281). `table` is implemented
// because it is the one an mrule capture asks for (mrule/list-table) and
// the kernel's ipmr rules carry no other selector worth filtering on
// (ipmr_rule_fill, net/ipv4/ipmr.c).
//
// The others are rejected rather than ignored, which is the policy every
// object in goip follows and matters more here than elsewhere: answering
// `ip rule show pref 100` with all twenty rules is a wrong answer that LOOKS
// like a superset, and the parity harness compares stdout, so it would be
// reported as a rendering divergence on nineteen lines rather than as a
// missing selector.
//
// The loop's order decides the abbreviations: the preference group and
// tun_id come first by matches(), so `t` is tun_id (refused) and `ta`,
// `l` and `lo` are table and lookup.
func parseRuleShowArgs(args []string) (ruleFilter, error) {
	var f ruleFilter
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case matchesPrefix(a, "preference"), matchesPrefix(a, "order"), matchesPrefix(a, "priority"),
			matchesPrefix(a, "tun_id"):
			return f, fmt.Errorf("rule show %q: %w", a, ErrNotImplemented)
		case a == "l3mdev":
			// strcmp, and ahead of lookup's matches(), so `l3mdev` is
			// not a table.
			return f, fmt.Errorf("rule show %q: %w", a, ErrNotImplemented)
		case matchesPrefix(a, "lookup"), matchesPrefix(a, ruleTableKeyCst):
			var err error
			if i, err = ruleNextArg(args, i); err != nil {
				return f, err
			}
			tid, ok := rtnlNameA2N(routeTableNames, args[i], math.MaxUint32)
			if !ok {
				return f, ruleInvarg("table id value is invalid\n", args[i])
			}
			f.tb = tid
		default:
			return f, fmt.Errorf("rule show %q: %w", a, ErrNotImplemented)
		}
	}
	return f, nil
}

// ruleShow sends the one request `ip rule show` sends and renders the
// replies f keeps.
//
// # The family substitution, which is the only interesting byte
//
// iprule_list_flush_or_save opens with:
//
//	int af = preferred_family;
//	if (af == AF_UNSPEC)
//		af = AF_INET;
//
// (ip/iprule.c:748-752), so a BARE `ip rule show` asks the kernel for IPv4
// rules, not for every family. That makes `ip rule show` and `ip -4 rule
// show` byte-identical requests as well as identical output, and it is the
// reason there is no `-4` pcap in the corpus — the claim is asserted by a
// parity row instead.
//
// The substitution is here, not in req.RuleShowDump, because this is where
// `ip` does it. rtnl_ruledump_req sends whatever family it is handed.
//
// It is also the one place where getting it wrong is SILENT: the kernel's
// strict-mode validator checks every fib_rule_hdr field except family
// (net/core/fib_rules.c:1271-1276), so an AF_UNSPEC request is accepted and
// answered — with rules from every family at once, which no `ip` invocation
// produces. A one-byte mistake that yields a plausible larger answer is
// exactly what the netlink tier's byte comparison is for.
//
// # -0 is not AF_PACKET's problem here
//
// `-0` sets preferred_family to AF_PACKET, which is not AF_UNSPEC, so it
// survives the substitution and reaches the kernel. The kernel has no
// AF_PACKET rules_ops, so fib_nl_dumprule finds no ops and the dump comes
// back empty rather than erroring. goip reproduces that by passing the family
// through, which costs nothing: there is no branch to write.
func ruleShow(c *runCtx, f ruleFilter) error {
	family := c.family
	if family == unix.AF_UNSPEC {
		family = unix.AF_INET
	}

	svc := service.New(c.src, c.nextSeq)
	rules, err := svc.Rules(family)
	if err != nil {
		return err
	}

	decoded := make([]xtcpnl.RuleInfo, len(rules))
	for i := range rules {
		decoded[i] = xtcpnl.RuleInfo(rules[i])
	}
	// One ip process, so one DS field table across the rules: an earlier
	// rule's tos or dscp decides how a later dscp 0 prints.
	var (
		ds     render.Dsfield
		realms render.Realms
	)
	views := make([]render.RuleView, 0, len(decoded))
	for i := range decoded {
		ri := decoded[i]
		if !f.keep(&ri) {
			continue
		}
		// print_rule's protocol guard (ip/iprule.c:552-557) is
		// `(protocol && protocol != RTPROT_KERNEL) || show_details > 0`.
		// Applied by clearing the presence bit rather than inside
		// RuleViewOf, so the renderer keeps the property every other view in
		// this package has: it is a pure function of decoded bytes, with no
		// CLI state threaded into it.
		//
		// Which makes this the cheapest -d in goip and the most easily got
		// wrong. Every rule the topology adds carries FRA_PROTOCOL with
		// value ZERO, so without -d the attribute is present, decoded, and
		// printed nowhere; a renderer holding a bare uint8 cannot tell those
		// sixteen rules from a rule that sent no attribute, and both goldens
		// agree until -d is asked for.
		if !c.detailed() && (ri.Protocol == 0 || ri.Protocol == unix.RTPROT_KERNEL) {
			ri.HasProtocol = false
		}
		views = append(views, render.RuleViewOfIn(ri, &ds, &realms))
	}

	if c.json {
		return json.NewEncoder(c.out).Encode(views)
	}
	for i := range views {
		if _, err := fmt.Fprint(c.out, views[i].Text()); err != nil {
			return err
		}
	}
	return nil
}
