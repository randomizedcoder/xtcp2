//go:build goip_write

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Tools and buckets the corpus counts are keyed by.
const (
	toolIPCst        = "ip"
	toolBridgeCst    = "bridge"
	toolTCCst        = "tc"
	toolSSCst        = "ss"
	toolEthtoolCst   = "ethtool"
	toolOtherCst     = "(other)"
	monitorCst       = "monitor"
	unattributedCst  = "(unattributed)"
	cmdJSONCst       = "cmd.json"
	pinVersionPrefix = "7_3_" // the parity pin's corpus directories, 7.3.x
)

// corpusKey is who a capture belongs to: the tool and the object it ran.
type corpusKey struct {
	Tool   string
	Object string
}

// corpusCounts is one key's share of the capture corpus.
type corpusCounts struct {
	PcapsPin   int // .pcap files under the pin's 7_3_* directories
	PcapsOlder int // .pcap files under every other directory
	WsRows     int // workbench rows: cmd.json files
}

// errBadCmdJSON is a cmd.json that does not parse or has no cmd.
var errBadCmdJSON = errors.New("bad cmd.json")

// listFiles is the corpus's files, slash-separated and relative to root,
// sorted. In a git checkout they are the tracked files, so a stray local
// capture is not counted; without git (the nix sandbox, whose source is the
// tracked files already) they are every file under root.
func listFiles(ctx context.Context, root string) ([]string, error) {
	if files, err := gitFiles(ctx, root); err == nil {
		return files, nil
	}
	return walkFiles(root)
}

// gitFiles is `git ls-files` under root, relative to root.
func gitFiles(ctx context.Context, root string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z", "--", ".")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, f := range bytes.Split(out, []byte{0}) {
		if len(f) > 0 {
			files = append(files, string(f))
		}
	}
	sort.Strings(files)
	return files, nil
}

// walkFiles is every regular file under root, relative to root.
func walkFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", root, err)
	}
	sort.Strings(files)
	return files, nil
}

// isPcap is whether a corpus file is a capture.
func isPcap(f string) bool {
	return strings.HasSuffix(f, ".pcap") || strings.HasSuffix(f, ".pcapng")
}

// countCorpus counts files (relative to the corpus root) by key, and
// returns the signature of every workbench row that runs ip. readCmd
// returns a cmd.json's bytes.
func countCorpus(files []string, readCmd func(rel string) ([]byte, error)) (map[corpusKey]*corpusCounts, map[string]bool, error) {
	out := map[corpusKey]*corpusCounts{}
	sigs := map[string]bool{}
	get := func(k corpusKey) *corpusCounts {
		c := out[k]
		if c == nil {
			c = &corpusCounts{}
			out[k] = c
		}
		return c
	}
	// Every directory's cmd.json is read once, here, so a capture beside
	// it and the row itself are attributed alike.
	dirKeys := map[string]corpusKey{}
	for _, f := range files {
		if path.Base(f) != cmdJSONCst {
			continue
		}
		data, err := readCmd(f)
		if err != nil {
			return nil, nil, err
		}
		cmd, err := cmdJSONCmd(data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", f, err)
		}
		k := cmdKey(cmd)
		if fields := strings.Fields(cmd); k.Tool == toolIPCst && path.Base(fields[0]) == toolIPCst {
			if s, ok := signature(fields[1:]); ok {
				sigs[s] = true
			}
		}
		dirKeys[path.Dir(f)] = k
		get(k).WsRows++
	}
	for _, f := range files {
		if !isPcap(f) {
			continue
		}
		k, ok := dirKeys[path.Dir(f)]
		if !ok {
			k = pathKey(f)
		}
		c := get(k)
		if strings.HasPrefix(f, pinVersionPrefix) {
			c.PcapsPin++
		} else {
			c.PcapsOlder++
		}
	}
	return out, sigs, nil
}

// cmdJSONCmd is the command line a workbench row's cmd.json runs.
func cmdJSONCmd(data []byte) (string, error) {
	var row struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal(data, &row); err != nil {
		return "", fmt.Errorf("%w: %w", errBadCmdJSON, err)
	}
	if strings.TrimSpace(row.Cmd) == "" {
		return "", fmt.Errorf("%w: no cmd", errBadCmdJSON)
	}
	return row.Cmd, nil
}

// monitorHelpers are the workbench's monitor wrappers, each the monitor of
// one tool.
var monitorHelpers = map[string]string{
	"xtcp2-nl-ipmon":    toolIPCst,
	"xtcp2-nl-brmon-ws": toolBridgeCst,
	"xtcp2-nl-tcmon":    toolTCCst,
}

// valueOptions are the options of tc, bridge, devlink, tipc and vdpa that
// take the next word as their value.
var valueOptions = map[string]bool{
	"-n": true, "-netns": true, "-N": true, "-cf": true, "-conf": true,
}

// cmdKey is the tool and object a command line runs.
func cmdKey(cmd string) corpusKey {
	fields := strings.Fields(cmd)
	tool := path.Base(fields[0])
	if t, ok := monitorHelpers[tool]; ok {
		return corpusKey{Tool: t, Object: monitorCst}
	}
	args := fields[1:]
	switch tool {
	case toolIPCst:
		return corpusKey{Tool: toolIPCst, Object: rowObject(args)}
	case toolSSCst:
		return corpusKey{Tool: toolSSCst, Object: "socket"}
	case toolEthtoolCst:
		// ethtool's "object" is its mode option (-C coalesce, -G ring);
		// a bare `ethtool DEV` shows the link settings.
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				return corpusKey{Tool: toolEthtoolCst, Object: a}
			}
		}
		return corpusKey{Tool: toolEthtoolCst, Object: "show"}
	case toolTCCst, toolBridgeCst, "devlink", "tipc", "vdpa":
		return corpusKey{Tool: tool, Object: subcommand(args)}
	default:
		return corpusKey{Tool: toolOtherCst, Object: tool}
	}
}

// subcommand is the first word after a tool's options; "batch" for a
// -batch run, whose objects are in its file.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-b" || a == "-batch" {
			return batchCst
		}
		if strings.HasPrefix(a, "-") {
			if valueOptions[a] {
				i++
			}
			continue
		}
		return a
	}
	return noObjectCst
}

// pathKey attributes a capture with no cmd.json beside it by where it sits.
func pathKey(f string) corpusKey {
	parts := strings.Split(f, "/")
	if len(parts) >= 4 && parts[1] == "link-write" {
		if k, ok := linkWriteKey(parts[2], parts[3]); ok {
			return k
		}
	}
	if len(parts) >= 4 && parts[1] == "dumps" && strings.HasPrefix(parts[2], "ip_") {
		word, _, _ := strings.Cut(strings.TrimPrefix(parts[2], "ip_"), "_")
		return corpusKey{Tool: toolIPCst, Object: rowObject([]string{word})}
	}
	if k, ok := fileKey(path.Base(f)); ok {
		return k
	}
	return corpusKey{Tool: unattributedCst, Object: unattributedCst}
}

// linkWriteGroups are the matrix capture groups (link-write/<group>/<row>)
// that are one object throughout.
var linkWriteGroups = map[string]corpusKey{
	"addr":              {toolIPCst, "address"},
	"addr-flush":        {toolIPCst, "address"},
	"addr-save":         {toolIPCst, "address"},
	"addr-show":         {toolIPCst, "address"},
	"addr-mcdump":       {toolIPCst, "maddress"},
	"addr-monitor":      {toolIPCst, monitorCst},
	"route":             {toolIPCst, "route"},
	"kinds":             {toolIPCst, "link"},
	"write":             {toolIPCst, "link"},
	"lacp_converged":    {toolIPCst, "link"},
	"lacp_no_partner":   {toolIPCst, "link"},
	"lacp_partner_down": {toolIPCst, "link"},
	"xfrm":              {toolIPCst, "xfrm"},
}

// rowWords are the row-name words of the mixed groups (rtnl, genl, brmpls)
// that are not an ip object's name.
var rowWords = map[string]corpusKey{
	"inet":    {toolIPCst, "link"}, // link set … inet
	"anycast": {toolIPCst, "maddress"},
	"nsid":    {toolIPCst, "netns"},
	"prefix":  {toolIPCst, monitorCst},
	"tcpm":    {toolIPCst, "tcp_metrics"},
	"mpls":    {toolIPCst, "route"},
	"route6":  {toolIPCst, "route"},
	"fdb":     {toolBridgeCst, "fdb"},
	"vlan":    {toolBridgeCst, "vlan"},
}

// linkWriteKey attributes a link-write capture by its group and row name.
func linkWriteKey(group, row string) (corpusKey, bool) {
	if k, ok := linkWriteGroups[group]; ok {
		return k, true
	}
	switch group {
	case "rtnl", "genl", "brmpls":
	default:
		return corpusKey{}, false
	}
	word, _, _ := strings.Cut(row, "_")
	k, ok := rowWords[word]
	if !ok {
		obj := rowObject([]string{word})
		if strings.HasPrefix(obj, "?") || obj == noObjectCst {
			return corpusKey{}, false
		}
		k = corpusKey{Tool: toolIPCst, Object: obj}
	}
	// An event row captures the object's monitor.
	if strings.HasSuffix(row, "_event") {
		k.Object = monitorCst
	}
	return k, true
}

// netlinkFiles names a capture by the netlink request it holds, longest
// prefix first where one prefixes another (getaddrlabel before getaddr).
var netlinkFiles = []struct {
	prefix string
	key    corpusKey
}{
	{"netlink_route_getaddrlabel", corpusKey{toolIPCst, "addrlabel"}},
	{"netlink_route_getaddr", corpusKey{toolIPCst, "address"}},
	{"netlink_route_getanycast", corpusKey{toolIPCst, "maddress"}},
	{"netlink_route_getmulticast", corpusKey{toolIPCst, "maddress"}},
	{"netlink_route_getlink", corpusKey{toolIPCst, "link"}},
	{"netlink_route_getvlan", corpusKey{toolBridgeCst, "vlan"}},
	{"netlink_route_getstats", corpusKey{toolIPCst, "stats"}},
	{"netlink_route_getroute", corpusKey{toolIPCst, "route"}},
	{"netlink_route_getnexthop", corpusKey{toolIPCst, "nexthop"}},
	{"netlink_route_getneightbl", corpusKey{toolIPCst, "ntable"}},
	{"netlink_route_getneigh", corpusKey{toolIPCst, "neighbor"}},
	{"netlink_route_getnetconf", corpusKey{toolIPCst, "netconf"}},
	{"netlink_route_getvrf", corpusKey{toolIPCst, "vrf"}},
	{"netlink_route_getrule", corpusKey{toolIPCst, "rule"}},
	{"netlink_route_gettoken", corpusKey{toolIPCst, "token"}},
	{"netlink_route_events", corpusKey{toolIPCst, monitorCst}},
	{"netlink_route_monitor", corpusKey{toolIPCst, monitorCst}},
	{"netlink_generic_fou", corpusKey{toolIPCst, "fou"}},
	{"netlink_generic_ila", corpusKey{toolIPCst, "ila"}},
	{"netlink_generic_macsec", corpusKey{toolIPCst, "macsec"}},
	{"netlink_generic_sc", corpusKey{toolIPCst, "macsec"}},
	{"netlink_generic_endpoint", corpusKey{toolIPCst, "mptcp"}},
	{"netlink_generic_limits", corpusKey{toolIPCst, "mptcp"}},
	{"netlink_generic_ns", corpusKey{toolIPCst, "ioam"}},
	{"netlink_generic_schema", corpusKey{toolIPCst, "ioam"}},
	{"netlink_generic_hmac", corpusKey{toolIPCst, "sr"}},
	{"netlink_generic_tunsrc", corpusKey{toolIPCst, "sr"}},
	{"netlink_generic_tcpm", corpusKey{toolIPCst, "tcp_metrics"}},
	{"netlink_generic_tunnel", corpusKey{toolIPCst, "l2tp"}},
	{"netlink_generic_session", corpusKey{toolIPCst, "l2tp"}},
	{"netlink_xfrm_", corpusKey{toolIPCst, "xfrm"}},
	{"netlink_sock_diag", corpusKey{toolSSCst, "socket"}},
}

// fileKey attributes a capture by its file name.
func fileKey(base string) (corpusKey, bool) {
	for _, nf := range netlinkFiles {
		if strings.HasPrefix(base, nf.prefix) {
			return nf.key, true
		}
	}
	return corpusKey{}, false
}

// readCorpusFile is countCorpus's readCmd over a real corpus root, opened
// as an os.Root so a cmd.json path cannot leave it.
func readCorpusFile(root *os.Root) func(rel string) ([]byte, error) {
	return func(rel string) ([]byte, error) {
		data, err := root.ReadFile(filepath.FromSlash(rel))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", rel, err)
		}
		return data, nil
	}
}
