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

// `ip token` is do_iptoken (ip/iptoken.c:191-216): ll_init_map's link dump
// first, before the verb is read, then the listing, an RTM_GETLINK dump of
// AF_INET6 that print_token filters, or the write, one RTM_SETLINK of an
// AF_INET6 ifinfomsg carrying IFLA_AF_SPEC { AF_INET6 { IFLA_INET6_TOKEN } }.
// Both read `dev` from the cache ll_init_map filled, and preferred_family
// reaches neither: the family is always AF_INET6. goip writes the request to
// GOIP_WRITE_OUT.

const (
	iftokSetVerbCst    = "set"
	iftokAddVerbCst    = "add"
	iftokDeleteVerbCst = "delete"
	iftokGetVerbCst    = "get"
	iftokHelpCst       = "help"
	// iftokNoSupportCst is print_token's complaint about a reply with
	// IFLA_PROTINFO but no IFLA_INET6_TOKEN, which ends the dump.
	iftokNoSupportCst  = "Seems there's no support for IPv6 token!"
	iftokDevInvalidCst = "dev is invalid"
)

// ErrTokenUsage is a refusal iptoken.c ends with exit(-1), 255: usage()
// (`help`, also as a word in set's loop), an unknown command, and
// lib/utils.c's invarg and NEXT_ARG's incomplete_command on `dev`.
var ErrTokenUsage = errors.New("token")

// iftokUsageCst is usage()'s text (ip/iptoken.c:36).
const iftokUsageCst = "Usage: ip token [ list | set | del | get ] [ TOKEN ] [ dev DEV ]"

// tokenUsage marks err as one of ErrTokenUsage's refusals.
func tokenUsage(err error) error {
	return fmt.Errorf("%w: %w", ErrTokenUsage, err)
}

// tokenHelpErr is usage().
func tokenHelpErr() error {
	return fmt.Errorf("%w: %s", ErrTokenUsage, iftokUsageCst)
}

// tokenListVerbs are do_iptoken's listing verbs, matched with matches() in
// its order, ahead of set, so `s` is show.
var tokenListVerbs = []string{listVerbCst, lstVerbCst, showVerbCst}

// runToken is do_iptoken. No verb is the listing; `get` is too.
func runToken(c *runCtx, args []string) error {
	svc := service.New(c.src, c.nextSeq)
	if err := tokenInitMap(c, svc); err != nil {
		return err
	}
	if len(args) == 0 {
		return tokenList(c, svc, nil)
	}
	switch v := args[0]; {
	case matchesAny(v, tokenListVerbs):
		return tokenList(c, svc, args[1:])
	case matchesPrefix(v, iftokSetVerbCst), matchesPrefix(v, iftokAddVerbCst):
		return writeOps.tokenSet(c, args[1:], false)
	case matchesPrefix(v, iftokDeleteVerbCst):
		return writeOps.tokenSet(c, args[1:], true)
	case matchesPrefix(v, iftokGetVerbCst):
		return tokenList(c, svc, args[1:])
	case matchesPrefix(v, iftokHelpCst):
		return tokenHelpErr()
	default:
		return fmt.Errorf("%w: Command %q is unknown, try \"ip token help\"", ErrTokenUsage, v)
	}
}

// tokenInitMap is ll_init_map, whose failure is "Dump terminated", exit 1.
func tokenInitMap(c *runCtx, svc *service.Service) error {
	links, err := svc.NeighTableLinks()
	if err != nil {
		return fmt.Errorf("%w: Dump terminated: %w", ErrDumpTerminated, err)
	}
	decoded := make([]xtcpnl.LinkInfo, len(links))
	for i := range links {
		decoded[i] = xtcpnl.LinkInfo(links[i])
	}
	c.lltab.Fill(decoded)
	return nil
}

// tokenDev is ll_name_to_index on a `dev` value, from the cache alone; a
// miss is invarg's "dev is invalid", exit(-1) (ip/iptoken.c:98-99, :144-145).
func tokenDev(c *runCtx, name string) (int32, error) {
	idx := c.lltab.NameToIndex(name)
	if idx == 0 {
		return 0, tokenUsage(invargErr(iftokDevInvalidCst, name))
	}
	return idx, nil
}

// tokenList is iptoken_list: the loop reads `dev` by strcmp and stops after
// it, skipping every other word; then the dump, filtered as print_token
// filters it. A reply with no IFLA_PROTINFO or no token ends the dump after
// the lines before it, "Dump terminated", exit 1.
func tokenList(c *runCtx, svc *service.Service, args []string) error {
	var ifindex int32
	for i := 0; i < len(args); i++ {
		if args[i] != devKeywordCst {
			continue
		}
		var err error
		if i, err = nextArg(args, i); err != nil {
			return tokenUsage(err)
		}
		if ifindex, err = tokenDev(c, args[i]); err != nil {
			return err
		}
		break
	}
	tokens, err := svc.LinkTokens()
	if err != nil {
		return fmt.Errorf("%w: Dump terminated: %w", ErrDumpTerminated, err)
	}
	views := make([]render.TokenView, 0, len(tokens))
	var dumpErr error
	for i := range tokens {
		lt := xtcpnl.LinkToken(tokens[i])
		if !tokenPrinted(&lt, ifindex) {
			continue
		}
		if dumpErr = tokenRenderable(c, &lt); dumpErr != nil {
			break
		}
		views = append(views, render.TokenViewOf(&lt, c.lltab))
	}
	if err := tokenRender(c, views); err != nil {
		return err
	}
	return dumpErr
}

// tokenPrinted is print_token's skips: not AF_INET6, ifindex 0, another
// device than `dev`'s, or a loopback or NOARP device.
func tokenPrinted(lt *xtcpnl.LinkToken, ifindex int32) bool {
	switch {
	case lt.Family != unix.AF_INET6, lt.Index == 0,
		ifindex > 0 && lt.Index != ifindex,
		lt.Flags&(unix.IFF_LOOPBACK|unix.IFF_NOARP) != 0:
		return false
	}
	return true
}

// tokenRenderable is print_token's two refusals, and goip's of a token
// that is not 16 bytes, which inet_ntop would read past.
func tokenRenderable(c *runCtx, lt *xtcpnl.LinkToken) error {
	switch {
	case !lt.HasProtinfo:
		return fmt.Errorf("%w: Dump terminated", ErrDumpTerminated)
	case lt.Token == nil:
		fmt.Fprintln(c.errOut, iftokNoSupportCst)
		return fmt.Errorf("%w: Dump terminated", ErrDumpTerminated)
	case len(lt.Token) != 16:
		return fmt.Errorf("%w: Dump terminated: an IFLA_INET6_TOKEN of %d bytes", ErrDumpTerminated, len(lt.Token))
	}
	return nil
}

// tokenRender prints the lines, or one JSON array of them.
func tokenRender(c *runCtx, views []render.TokenView) error {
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
