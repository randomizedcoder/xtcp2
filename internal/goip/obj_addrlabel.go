package goip

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// ErrAddrLabelUsage is a refusal ipaddrlabel.c ends with exit(-1), 255:
// usage() (`help`), an unknown command, and lib/utils.c's invarg and
// NEXT_ARG's incomplete_command in ipaddrlabel_modify's loop.
var ErrAddrLabelUsage = errors.New("addrlabel")

// ErrAddrLabelDumpTerminated is ipaddrlabel_list's failed dump: "Dump
// terminated" and return 1, which do_cmd negates, so ip exits 255
// (ip/ipaddrlabel.c:117-120). `ip -4 addrlabel list` is one: the kernel
// has no AF_INET addrlabel dump and refuses it with EOPNOTSUPP.
var ErrAddrLabelDumpTerminated = errors.New("addrlabel list")

// addrLabelUsageCst is usage()'s text (ip/ipaddrlabel.c:38-40).
const addrLabelUsageCst = "Usage: ip addrlabel { add | del } prefix PREFIX [ dev DEV ] [ label LABEL ]\n" +
	"       ip addrlabel [ list | flush | help ]"

// addrLabelShowVerbs are the three spellings do_ipaddrlabel accepts for the
// listing (ip/ipaddrlabel.c, in its order): list, lst, show. The order matches
// rule's, and like rule the abbreviations fall out of it (l -> list, s -> show,
// ls -> lst).
var addrLabelShowVerbs = []string{listVerbCst, lstVerbCst, showVerbCst}

// addrLabelUsage marks err as one of ErrAddrLabelUsage's refusals.
func addrLabelUsage(err error) error {
	return fmt.Errorf("%w: %w", ErrAddrLabelUsage, err)
}

// runAddrLabel is do_ipaddrlabel: the listing, then add, delete, flush and
// help, each by matches() in that order, and any other word "Command ... is
// unknown", exit(-1) (ip/ipaddrlabel.c:244-263).
func runAddrLabel(c *runCtx, args []string) error {
	if len(args) > 0 {
		verb := args[0]
		switch {
		case matchesAny(verb, addrLabelShowVerbs):
		case matchesPrefix(verb, addrLabelAddVerbCst):
			return writeOps.addrLabelModify(c, unix.RTM_NEWADDRLABEL, args[1:])
		case matchesPrefix(verb, addrLabelDelVerbCst):
			return writeOps.addrLabelModify(c, unix.RTM_DELADDRLABEL, args[1:])
		case matchesPrefix(verb, addrLabelFlushVerbCst):
			return writeOps.addrLabelFlush(c, args[1:])
		case matchesPrefix(verb, helpVerbCst):
			return fmt.Errorf("%w: %s", ErrAddrLabelUsage, addrLabelUsageCst)
		default:
			return fmt.Errorf("%w: Command %q is unknown, try \"ip addrlabel help\"", ErrAddrLabelUsage, verb)
		}
		args = args[1:]
	}
	// A bare `ip addrlabel` is a list (ip/ipaddrlabel.c:do_ipaddrlabel argc<1).
	if err := parseAddrLabelShowArgs(args); err != nil {
		return err
	}
	return addrLabelShow(c)
}

// parseAddrLabelShowArgs rejects every selector. `ip addrlabel show` takes
// none: ipaddrlabel_list refuses any argument and returns -1, exit 1
// (ip/ipaddrlabel.c:106-109).
func parseAddrLabelShowArgs(args []string) error {
	if len(args) == 0 {
		return nil
	}
	return fmt.Errorf("%w: \"ip addrlabel show\" does not take any arguments", ErrInvalidArgument)
}

// addrLabelShow sends the one request `ip addrlabel show` sends and renders the
// replies.
//
// # The family substitution
//
// ipaddrlabel_list opens with `af = preferred_family; if (af == AF_UNSPEC) af =
// AF_INET6;` (ip/ipaddrlabel.c:101-104), so a bare `ip addrlabel show` asks for
// AF_INET6 — the addrlabel table is IPv6-only. That makes `ip addrlabel show` and
// `ip -6 addrlabel show` byte-identical requests as well as identical output, the
// `rule`/`-4` relationship, which is why there is no `-6` pcap in the corpus and
// the claim is asserted by a parity row instead. The substitution is here, not in
// req.AddrLabelShowDump, because this is where `ip` does it.
func addrLabelShow(c *runCtx) error {
	svc := service.New(c.src, c.nextSeq)
	rows, err := svc.AddrLabels(addrLabelFamily(c))
	if err != nil {
		return fmt.Errorf("%w: Dump terminated: %w", ErrAddrLabelDumpTerminated, err)
	}

	views := make([]render.AddrLabelView, 0, len(rows))
	for i := range rows {
		ai := xtcpnl.AddrLabelInfo(rows[i])
		// print_addrlabel names a per-device entry by ll_index_to_name
		// (ip/ipaddrlabel.c:80-85): the listing filled no cache, so the
		// first such entry costs a link get by index, after the dump.
		dev := ""
		if ai.Index != 0 {
			dev = genlIndexToName(c, ai.Index)
		}
		v, verr := render.AddrLabelViewOfDev(ai, dev)
		if verr != nil {
			return verr
		}
		views = append(views, v)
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

// addrLabelFamily is the listing's and the flush's `af`: preferred_family,
// AF_INET6 if unset (ip/ipaddrlabel.c:101-104, :221-224).
func addrLabelFamily(c *runCtx) uint8 {
	if c.family == unix.AF_UNSPEC {
		return unix.AF_INET6
	}
	return c.family
}
