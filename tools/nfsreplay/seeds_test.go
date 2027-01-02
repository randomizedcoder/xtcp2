package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// authSysFlavor is AUTH_SYS: the replay package names only RPCSEC_GSS.
const authSysFlavor = 1

// rawCall is an RPC call's bytes: to PROGRAM's version VERS, procedure
// PROC, with a credential of FLAVOR and no body, and no arguments.
func rawCall(program, vers, proc, flavor uint32) []byte {
	return join(u32(0x0a0b0c0d), u32(0), u32(2), u32(program), u32(vers), u32(proc),
		u32(flavor), u32(0), u32(0), u32(0))
}

// seedCall is a message of RAW, parsed as a call, or a reply for
// ISREPLY.
func seedMessage(t *testing.T, raw []byte, isReply bool) *message {
	t.Helper()
	m := &message{raw: raw}
	if isReply {
		m.rpc = rpcMsg{replyStat: 0}
		return m
	}
	var err error
	m.rpc, err = parseRPC(raw)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestIsSeed(t *testing.T) {
	gss := rawCall(progNFS, 3, 1, rpcGSS)
	rows := []struct {
		description string
		m           *message
		expected    bool
	}{
		{"an NFSv3 call under AUTH_SYS", seedMessage(t, rawCall(progNFS, 3, 1, authSysFlavor), false), true},
		{"an NFSv3 NULL call under AUTH_NONE", seedMessage(t, rawCall(progNFS, 3, 0, 0), false), true},
		{"an NFSv4.1 COMPOUND under AUTH_SYS", seedMessage(t, rawCall(progNFS, 4, 1, authSysFlavor), false), true},
		{"boundary: a call of the callback program, which a client answers", seedMessage(t, rawCall(0x40000000, 1, 1, authSysFlavor), false), false},
		{"negative: a mount protocol call, answered by rpc.mountd", seedMessage(t, rawCall(progMountd, 3, 1, authSysFlavor), false), false},
		{"negative: an NFS reply", seedMessage(t, rawCall(progNFS, 3, 1, authSysFlavor), true), false},
		{"negative: a call under RPCSEC_GSS", seedMessage(t, gss, false), false},
		{"negative: a call wrapped by the integrity service", &message{
			raw: gss, rpc: rpcMsg{call: true, prog: progNFS, wrapped: wrappedIntegrity},
		}, false},
		{"corner: bytes too short to hold a credential", &message{
			raw: rawCall(progNFS, 3, 1, authSysFlavor)[:20], rpc: rpcMsg{call: true, prog: progNFS},
		}, false},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			if got := isSeed(row.m); got != row.expected {
				t.Errorf("isSeed = %v, want %v", got, row.expected)
			}
		})
	}
}

func TestWriteSeeds(t *testing.T) {
	c := &capture{name: "nfsv3", messages: []*message{
		{Frame: 70, raw: rawCall(progNFS, 3, 1, authSysFlavor), rpc: rpcMsg{call: true, prog: progNFS, vers: 3}},
		{Frame: 90, raw: rawCall(progNFS, 3, 1, authSysFlavor), rpc: rpcMsg{}}, // the reply
		{Frame: 120, raw: rawCall(progNFS, 3, 2, authSysFlavor), rpc: rpcMsg{call: true, prog: progNFS, vers: 3}},
	}}
	other := &capture{name: "nfsv41-sys", messages: []*message{
		{Frame: 1, raw: rawCall(progNFS, 4, 1, authSysFlavor), rpc: rpcMsg{call: true, prog: progNFS, vers: 4}},
	}}
	rows := []struct {
		description string
		captures    []*capture
		expected    int
		names       []string
	}{
		{"boundary: no captures, no seeds", nil, 0, []string{}},
		{"boundary: a capture with nothing that can be sent again",
			[]*capture{{name: "nfsv41-krb5p", messages: c.messages[1:2]}}, 0, []string{}},
		{"the calls, named by capture, frame and version", []*capture{c, other}, 3,
			[]string{"nfsv3-000000-v3.rpc", "nfsv3-000002-v3.rpc", "nfsv41-sys-000000-v4.rpc"}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			dir := t.TempDir()
			n, err := writeSeeds(row.captures, dir)
			if err != nil {
				t.Fatal(err)
			}
			if n != row.expected {
				t.Errorf("wrote %d seeds, want %d", n, row.expected)
			}
			names, err := filepath.Glob(filepath.Join(dir, "*.rpc"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range names {
				names[i] = filepath.Base(names[i])
			}
			sort.Strings(names)
			if got, want := strings.Join(names, ","), strings.Join(row.names, ","); got != want {
				t.Errorf("files = %s, want %s", got, want)
			}
			// a seed is its call's bytes, whole
			if n > 0 {
				b, err := os.ReadFile(filepath.Join(dir, "nfsv3-000000-v3.rpc"))
				if err == nil && string(b) != string(c.messages[0].raw) {
					t.Errorf("the seed holds %x, want the call's bytes %x", b, c.messages[0].raw)
				}
			}
		})
	}
}

// TestCorpusSeeds writes the committed corpus's seeds and checks each is
// a call the kernel's nfsd answers: of the NFS program, under a flavor
// that needs no context.
func TestCorpusSeeds(t *testing.T) {
	dir := t.TempDir()
	total := 0
	for _, c := range corpusCaptures(t) {
		n, err := writeSeeds([]*capture{c}, dir)
		if err != nil {
			t.Fatal(err)
		}
		total += n
		calls := 0
		for _, m := range c.messages {
			if m.rpc.call && m.rpc.prog == progNFS {
				calls++
			}
		}
		t.Logf("%s: %d seeds over %d NFS calls", c.name, n, calls)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.rpc"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != total {
		t.Fatalf("%d files written for %d seeds", len(files), total)
	}
	// the corpus is committed, so a count this far below what it holds
	// says calls were skipped rather than written
	if total < 450 {
		t.Errorf("%d seeds over the corpus, expected at least 450", total)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m, err := parseRPC(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		if !m.call || m.prog != progNFS || be32(b[24:28]) == rpcGSS {
			t.Errorf("%s: not a call the kernel's nfsd takes as it is", filepath.Base(f))
		}
	}
	t.Logf("corpus: %d seeds", total)
}
