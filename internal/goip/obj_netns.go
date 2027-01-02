package goip

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// `ip netns` is do_netns (ip/ipnetns.c). Its netlink verbs are list-id, an
// RTM_GETNSID dump or get that print_nsid renders, and set, one RTM_NEWNSID;
// the reads of NETNS_RUN_DIR and /proc are in obj_netns_read.go. add,
// attach, delete and exec make mounts or run a program, and are
// ErrNotImplemented.
//
// Both verbs name namespaces by their files under /run/netns, and the
// kernel by a descriptor of one: NETNSA_FD. list-id's netns_map_init first
// asks, file by file in directory order, for each one's nsid, so it can name
// the dump's peers. The descriptor is a slot in the asking process's table,
// so goip's is not ip's; the matrix accepts that one value (the allowlist's
// NETNSA_FD entries).

const (
	netnsListIDVerbCst = "list-id"
	netnsCookieVerbCst = "cookie"
	netnsHelpVerbCst   = "help"
	netnsAddVerbCst    = "add"
	netnsSetVerbCst    = "set"
	netnsTargetKeyCst  = "target-nsid"
	netnsNsidKeyCst    = "nsid"
	// netnsNameMaxCst is NAME_MAX, invalid_name's length bound.
	netnsNameMaxCst = 255
	// netnsNullArgCst is how glibc prints the NULL argv[1] that list-id's
	// invarg passes when the negative value was the last word.
	netnsNullArgCst = "(null)"
)

// ErrNetnsUsage is a refusal ipnetns.c ends with exit(-1), 255: usage()
// (`help`, and list-id's unknown word), an unknown command, do_netns's
// invalid_name, and lib/utils.c's invarg, duparg and NEXT_ARG's
// incomplete_command in list-id's and set's arguments.
var ErrNetnsUsage = errors.New("netns")

// netnsUsageCst is usage()'s text (ip/ipnetns.c:29-45).
const netnsUsageCst = "Usage:\tip netns list\n" +
	"\tip netns add NAME\n" +
	"\tip netns attach NAME PID\n" +
	"\tip netns set NAME NETNSID\n" +
	"\tip [-all] netns delete [NAME]\n" +
	"\tip netns identify [PID]\n" +
	"\tip netns pids NAME\n" +
	"\tip netns cookie [NAME | PID]\n" +
	"\tip [-all] netns exec [NAME] cmd ...\n" +
	"\tip netns monitor\n" +
	"\tip netns list-id [target-nsid POSITIVE-INT] [nsid POSITIVE-INT]\n" +
	"NETNSID := auto | POSITIVE-INT"

// netnsUsage marks err as one of ErrNetnsUsage's refusals.
func netnsUsage(err error) error {
	return fmt.Errorf("%w: %w", ErrNetnsUsage, err)
}

// netnsRunDir is NETNS_RUN_DIR, a variable so the tests can point it at a
// directory of their own.
var netnsRunDir = "/run/netns"

// netnsListVerbs are do_netns's first arm, ahead of list-id, so `l` is
// list.
var netnsListVerbs = []string{listVerbCst, showVerbCst, lstVerbCst}

// runNetns is do_netns, its verbs matched with matches() in its order.
func runNetns(c *runCtx, args []string) error {
	if len(args) == 0 {
		return netnsList(c)
	}
	if len(args) > 1 && netnsInvalidName(args[1]) {
		return netnsUsage(fmt.Errorf("%w: Invalid netns name %q", ErrInvalidArgument, args[1]))
	}
	switch v := args[0]; {
	case matchesAny(v, netnsListVerbs):
		return netnsList(c)
	case matchesPrefix(v, netnsListIDVerbCst):
		return netnsListID(c, service.New(c.src, c.nextSeq), args[1:])
	case matchesPrefix(v, netnsHelpVerbCst):
		return fmt.Errorf("%w: %s", ErrNetnsUsage, netnsUsageCst)
	case matchesPrefix(v, netnsAddVerbCst):
		return fmt.Errorf("netns %s: %w", v, ErrNotImplemented)
	case matchesPrefix(v, netnsSetVerbCst):
		return writeOps.netnsSet(c, args[1:])
	case matchesPrefix(v, "delete"):
		return fmt.Errorf("netns %s: %w", v, ErrNotImplemented)
	case matchesPrefix(v, identifyVerbCst):
		return netnsIdentify(c, args[1:])
	case matchesPrefix(v, pidsVerbCst):
		return netnsPids(c, args[1:])
	case v == netnsCookieVerbCst:
		return netnsCookieOf(c, args[1:])
	case matchesPrefix(v, execVerbCst):
		return fmt.Errorf("netns %s: %w", v, ErrNotImplemented)
	case matchesPrefix(v, monitorVerbCst):
		return netnsMonitor(c)
	case matchesPrefix(v, "attach"):
		return fmt.Errorf("netns %s: %w", v, ErrNotImplemented)
	default:
		return fmt.Errorf("%w: Command %q is unknown, try \"ip netns help\"", ErrNetnsUsage, v)
	}
}

// netnsInvalidName is invalid_name, which do_netns applies to the word after
// the verb, whatever the verb.
func netnsInvalidName(name string) bool {
	return name == "" || len(name) > netnsNameMaxCst || strings.Contains(name, "/") ||
		name == "." || name == ".."
}

// netnsMap is netns_map_init's cache: nsid to name.
type netnsMap map[int32]string

// netnsNames is NETNS_RUN_DIR's entries.
func netnsNames() ([]string, error) { return dirNames(netnsRunDir) }

// netnsNsid is netns_id_from_name: the file's nsid in this namespace, asked
// by descriptor. ok is false when the file will not open (no request), the
// kernel refuses, or the reply has no NETNSA_NSID; an unassigned nsid is
// negative and ok.
func netnsNsid(svc *service.Service, path string) (nsid int32, ok bool) {
	fd, err := netnsOpen(path)
	if err != nil {
		return 0, false
	}
	// open(2) returns a non-negative int, so the bound never fails.
	u, uok := cint.U32(fd)
	var ni model.Nsid
	if uok {
		ni, err = svc.NsidByFD(u)
	}
	// A failed close is EBADF, a bug in this file; the reply is not trusted
	// then.
	if cerr := unix.Close(fd); cerr != nil || !uok || err != nil || !ni.HasNSID {
		return 0, false
	}
	return ni.NSID, true
}

// netnsMapInit is netns_map_init: each name's nsid, the assigned ones
// cached, the first name for an nsid kept. ok is false when there is no
// directory to read.
func netnsMapInit(svc *service.Service) (m netnsMap, ok bool) {
	m = netnsMap{}
	names, err := netnsNames()
	if err != nil {
		return m, false
	}
	for _, name := range names {
		nsid, ok := netnsNsid(svc, filepath.Join(netnsRunDir, name))
		if _, dup := m[nsid]; ok && nsid >= 0 && !dup {
			m[nsid] = name
		}
	}
	return m, true
}

// netnsNameMap is netns_map_init's map for this run. It is read once per
// process, so a batch's later lines use the first line's names, less those
// print_nsid took out; a missing directory is tried again.
func (c *runCtx) netnsNameMap(svc *service.Service) netnsMap {
	if c.carry.netns != nil {
		return c.carry.netns
	}
	m, ok := netnsMapInit(svc)
	if ok {
		c.carry.netns = m
	}
	return m
}

// netnsGetName is netns_get_name: the directory again, name by name, until
// one's nsid is nsid. Each name asked is one more request.
func netnsGetName(svc *service.Service, nsid int32) (string, bool) {
	if nsid < 0 {
		return "", false
	}
	names, err := netnsNames()
	if err != nil {
		return "", false
	}
	for _, name := range names {
		if id, ok := netnsNsid(svc, filepath.Join(netnsRunDir, name)); ok && id >= 0 && id == nsid {
			return name, true
		}
	}
	return "", false
}

// netnsListIDArgs is netns_list_id's loop: `target-nsid` and `nsid` by
// strcmp, each once; any other word is usage(). Every refusal exits -1.
type netnsListIDArgs struct {
	target, nsid int32
}

func (a *netnsListIDArgs) parse(args []string) error {
	a.target, a.nsid = -1, -1
	for i := 0; i < len(args); i++ {
		var dst *int32
		switch args[i] {
		case netnsTargetKeyCst:
			dst = &a.target
		case netnsNsidKeyCst:
			dst = &a.nsid
		default:
			return fmt.Errorf("%w: %s", ErrNetnsUsage, netnsUsageCst)
		}
		key := args[i]
		if *dst >= 0 {
			return netnsUsage(dupargErr(key, key))
		}
		var err error
		if i, err = nextArg(args, i); err != nil {
			return netnsUsage(err)
		}
		v, ok := getInteger(args[i], 0)
		if !ok {
			return netnsUsage(invargErr(fmt.Sprintf("%q value is invalid", key), args[i]))
		}
		if v < 0 {
			// invarg is handed argv[1], the word after the value.
			next := netnsNullArgCst
			if i+1 < len(args) {
				next = args[i+1]
			}
			return netnsUsage(invargErr(fmt.Sprintf("%q value should be >= 0", key), next))
		}
		*dst = int32(v)
	}
	return nil
}

// netnsListID is netns_list_id: netns_map_init's requests, then the get
// by nsid, or the dump.
func netnsListID(c *runCtx, svc *service.Service, args []string) error {
	m := c.netnsNameMap(svc)
	var a netnsListIDArgs
	if err := a.parse(args); err != nil {
		return err
	}
	hasTarget := a.target >= 0
	if a.nsid >= 0 {
		ni, err := svc.NsidGet(a.nsid, a.target, hasTarget)
		if err != nil {
			return err
		}
		views, perr := netnsViews(svc, m, []xtcpnl.NsidInfo{xtcpnl.NsidInfo(ni)})
		if err := netnsRender(c, views); err != nil {
			return err
		}
		return perr
	}
	dump, err := svc.Nsids(a.target, hasTarget)
	if err != nil {
		return fmt.Errorf("%w: Dump terminated: %w", ErrDumpTerminated, err)
	}
	nis := make([]xtcpnl.NsidInfo, len(dump))
	for i := range dump {
		nis[i] = xtcpnl.NsidInfo(dump[i])
	}
	views, perr := netnsViews(svc, m, nis)
	if err := netnsRender(c, views); err != nil {
		return err
	}
	return perr
}

// netnsViews is print_nsid over the replies: a reply with no NETNSA_NSID
// ends them, "BUG: NETNSA_NSID is missing", exit 1, after the lines before
// it. Each name is the cache's for the current nsid when the reply has one,
// else the nsid, taken out of the cache once printed; failing that the
// directory is walked again for the nsid, and a name found is cached.
func netnsViews(svc *service.Service, m netnsMap, nis []xtcpnl.NsidInfo) ([]render.NsidView, error) {
	views := make([]render.NsidView, 0, len(nis))
	for i := range nis {
		ni := &nis[i]
		if !ni.HasNSID {
			return views, fmt.Errorf("%w: BUG: NETNSA_NSID is missing", ErrDumpTerminated)
		}
		key := ni.NSID
		if ni.HasCurrentNSID {
			key = ni.CurrentNSID
		}
		// netnsMapInit caches no negative nsid, so an unassigned key misses.
		name, ok := m[key]
		if ok {
			delete(m, key)
		} else if name, ok = netnsGetName(svc, ni.NSID); ok {
			if _, dup := m[ni.NSID]; !dup {
				m[ni.NSID] = name
			}
		}
		views = append(views, render.NsidViewOf(ni, false, name))
	}
	return views, nil
}

// netnsRender prints the lines, or one JSON array of them.
func netnsRender(c *runCtx, views []render.NsidView) error {
	return writeViews(c, views)
}

// netnsOpen opens a namespace file read-only, a variable so the tests can
// answer from paths of their own. ip opens without O_NONBLOCK, so a FIFO
// named as the namespace hangs it until a writer comes; goip opens at once,
// and the kernel refuses the descriptor as it does any file that is not a
// namespace.
var netnsOpen = func(path string) (int, error) {
	return unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
}
