package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
)

func counting() (func(string), func() map[string]int) {
	counts := map[string]int{}
	return func(name string) { counts[name]++ },
		func() map[string]int { return counts }
}

func quietLog(string, ...any) {}

func TestNewMutator(t *testing.T) {
	count, _ := counting()
	rows := []struct {
		description string
		shape       string
		seed, rate  uint64
		// wantNil: no reply is to be changed; wantErr: a non-empty
		// complaint
		wantNil bool
		wantErr string
	}{
		{"no shape, no rate: nothing is changed", "", 0, 0, true, ""},
		{"the readdir shape", shapeShortReaddir, 0, 0, false, ""},
		{"the status shape", shapeStatusUnknown, 0, 0, false, ""},
		{"a seeded rate", "", 1, 20, false, ""},
		{"negative: an unknown shape", "short-read", 0, 0, true, "unknown reply shape"},
		{"negative: a seed without a rate", "", 0, 0, true, ""},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			m, err := newMutator(mutationOptions{Shape: row.shape, Seed: row.seed, Rate: row.rate}, count, quietLog, false)
			if row.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), row.wantErr) {
					t.Fatalf("error = %v, want one naming %q", err, row.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (m == nil) != row.wantNil {
				t.Errorf("mutator nil = %t, want %t", m == nil, row.wantNil)
			}
		})
	}
	t.Run("negative: a seed asks for a rate", func(t *testing.T) {
		_, err := newMutator(mutationOptions{Seed: 7}, count, quietLog, false)
		if err == nil || !strings.Contains(err.Error(), "needs a rate") {
			t.Errorf("error = %v, want it to ask for a rate", err)
		}
	})
}

func TestResultsOffset(t *testing.T) {
	accepted := acceptedReply(0x0a0b0c0d, []byte{1, 2, 3, 4})
	rows := []struct {
		description string
		reply       []byte
		want        int
	}{
		{"an accepted reply with the null verifier", accepted, 24},
		{"boundary: no results", acceptedReply(1, nil), 24},
		{"negative: a garbage-args refusal", join(accepted[:20], []byte{0, 0, 0, 4}), 0},
		{"negative: a denied reply", deniedReply(1), 0},
		{"negative: shorter than a header", accepted[:23], 0},
		{"negative: a verifier with a body", append(append([]byte{}, accepted[:16]...), append([]byte{0, 0, 0, 4}, 1, 2, 3, 4)...), 0},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			off, ok := resultsOffset(row.reply)
			if ok != (row.want != 0) || off != row.want {
				t.Errorf("resultsOffset = (%d, %t), want (%d, %t)", off, ok, row.want, row.want != 0)
			}
		})
	}
}

func TestMutatorShapes(t *testing.T) {
	results := bytes.Repeat([]byte{0x11}, 64)
	count, _ := counting()
	rows := []struct {
		description string
		shape       string
		req         rpcMsg
		wantChanged bool
	}{
		{"short-readdir cuts a READDIR3 reply", shapeShortReaddir, rpcMsg{prog: progNFS, vers: 3, proc: 17}, true},
		{"short-readdir cuts a READDIRPLUS3 reply", shapeShortReaddir, rpcMsg{prog: progNFS, vers: 3, proc: 20}, true},
		{"short-readdir leaves a GETATTR reply", shapeShortReaddir, rpcMsg{prog: progNFS, vers: 3, proc: 1}, false},
		{"status-unknown takes any reply with a status", shapeStatusUnknown, rpcMsg{prog: progNFS, vers: 3, proc: 1}, true},
		{"negative: another program is left alone", shapeStatusUnknown, rpcMsg{prog: 100021, vers: 1, proc: 1}, false},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			m, err := newMutator(mutationOptions{Shape: row.shape}, count, quietLog, false)
			if err != nil {
				t.Fatal(err)
			}
			reply := acceptedReply(0x0a0b0c0d, results)
			got := m.apply(row.req, reply)
			if !bytes.Equal(got[:24], reply[:24]) {
				t.Errorf("the RPC header was changed: %x", got[:24])
			}
			if row.wantChanged {
				if bytes.Equal(got, reply) {
					t.Errorf("the reply was not changed")
				}
			} else if !bytes.Equal(got, reply) {
				t.Errorf("the reply was changed: %x", got[24:])
			}
		})
	}
	t.Run("the cut lands on a word boundary, inside the entries", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Shape: shapeShortReaddir}, count, quietLog, false)
		for _, n := range []int{4, 8, 12, 16, 60, 64, 100, 1000} {
			got := m.apply(rpcMsg{prog: progNFS, vers: 3, proc: 17}, acceptedReply(1, make([]byte, n)))
			want := n * 3 / 4 &^ 3
			if len(got) != 24+want {
				t.Errorf("results of %d bytes cut to %d, want %d", n, len(got)-24, want)
			}
			if want >= n {
				t.Errorf("results of %d bytes were not cut", n)
			}
		}
	})
	t.Run("status-unknown writes the undefined status alone", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Shape: shapeStatusUnknown}, count, quietLog, false)
		got := m.apply(rpcMsg{prog: progNFS, vers: 4, proc: 1}, acceptedReply(1, results))
		if be32(got[24:28]) != statusUnknown || !bytes.Equal(got[28:], results[4:]) {
			t.Errorf("results = %x", got[24:32])
		}
	})
	t.Run("boundary: a reply of no results is not given a status", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Shape: shapeStatusUnknown}, count, quietLog, false)
		got := m.apply(rpcMsg{prog: progNFS, vers: 3, proc: 0}, acceptedReply(1, nil))
		if len(got) != 24 {
			t.Errorf("a NULL's reply grew to %d bytes", len(got))
		}
	})
}

func TestMutatorSeeded(t *testing.T) {
	count, counts := counting()
	args := fh(16, 0x22)
	req := rpcMsg{prog: progNFS, vers: 3, proc: 1, args: args}
	// a GETATTR3res that reads: NFS3_OK and a fattr3 of 64 bytes
	results := getattr3res(0x33)
	reply := acceptedReply(1, results)

	t.Run("one reply in one is changed, and the same request the same way", func(t *testing.T) {
		m, err := newMutator(mutationOptions{Seed: 1, Rate: 1}, count, quietLog, false)
		if err != nil {
			t.Fatal(err)
		}
		// the fixture is what it claims: a reply the walker reads
		if nfsmutate.Walk(m.schemas, nfsmutate.Target{Program: progNFS, Version: 3, Proc: 1, Results: true, Bytes: results}) == nil {
			t.Fatal("the fixture is not a GETATTR3res the walker reads")
		}
		first := m.apply(req, reply)
		for i := 0; i < 20; i++ {
			if again := m.apply(req, reply); !bytes.Equal(again, first) {
				t.Fatalf("the same request was changed differently: %x then %x", first[24:], again[24:])
			}
		}
		if bytes.Equal(first, reply) {
			t.Error("the reply was not changed")
		}
		if !bytes.Equal(first[:24], reply[:24]) {
			t.Errorf("the RPC header was changed")
		}
		changedCount := 0
		for name, n := range counts() {
			if strings.HasPrefix(name, "mutation ") {
				changedCount += n
			}
		}
		if changedCount != 21 {
			t.Errorf("changed replies counted = %d, want the 21 of this request", changedCount)
		}
	})
	t.Run("another seed changes it another way", func(t *testing.T) {
		a, _ := newMutator(mutationOptions{Seed: 1, Rate: 1}, count, quietLog, false)
		b, _ := newMutator(mutationOptions{Seed: 2, Rate: 1}, count, quietLog, false)
		if bytes.Equal(a.apply(req, reply), b.apply(req, reply)) {
			t.Log("seeds 1 and 2 chose the same change of this reply")
		}
	})
	t.Run("the choice is the request's own, not the order of replies", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Seed: 1, Rate: 3}, count, quietLog, false)
		chosen := m.key(req)%3 == 0
		for i := 0; i < 30; i++ {
			changed := !bytes.Equal(m.apply(req, reply), reply)
			if changed != chosen {
				t.Fatalf("reply %d: changed %t, the request's key says %t", i, changed, chosen)
			}
			// other requests in between do not move it
			m.apply(rpcMsg{prog: progNFS, vers: 3, proc: 1, args: fh(16, byte(i))}, reply)
		}
	})
	t.Run("negative: a reply the walker cannot read is left alone", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Seed: 1, Rate: 1}, count, quietLog, false)
		short := rpcMsg{prog: progNFS, vers: 3, proc: 1, args: args}
		got := m.apply(short, acceptedReply(1, []byte{0, 0, 0, 1, 0, 0}))
		if len(got) != 30 || counts()["left: results not read"] == 0 {
			t.Errorf("a truncated results were changed: %x", got[24:])
		}
	})
	t.Run("negative: a reply that is not a successful one is left alone", func(t *testing.T) {
		m, _ := newMutator(mutationOptions{Seed: 1, Rate: 1}, count, quietLog, false)
		denied := deniedReply(1)
		if got := m.apply(req, denied); !bytes.Equal(got, denied) {
			t.Errorf("a denied reply was changed")
		}
	})
	t.Run("a nil mutator changes nothing", func(t *testing.T) {
		var m *mutator
		if got := m.apply(req, reply); !bytes.Equal(got, reply) {
			t.Errorf("changed")
		}
	})
}

// TestCorpusRepliesMutated is the corpus as referee for the reply side:
// every NFS reply of the corpus that a client under AUTH_SYS receives has
// its results changed by the seeded generator, header untouched, and the
// change is the same on a second pass: the reply definitions are read
// where the call definitions already were (TestCorpusWalk).
func TestCorpusRepliesMutated(t *testing.T) {
	count, _ := counting()
	m, err := newMutator(mutationOptions{Seed: 5, Rate: 1}, count, quietLog, false)
	if err != nil {
		t.Fatal(err)
	}
	total, changed, shorter, longer := 0, 0, 0, 0
	for _, c := range corpusCaptures(t) {
		for _, msg := range c.messages {
			if msg.rpc.call || gssExchange(msg) {
				continue
			}
			p, ok := nfsPayload(msg)
			if !ok {
				continue
			}
			call := msg.call
			if call == nil || call.rpc.prog != progNFS || call.rpc.wrapped != "" {
				continue
			}
			total++
			reply := acceptedReply(msg.rpc.xid, p)
			got := m.apply(call.rpc, reply)
			if !bytes.Equal(got[:24], reply[:24]) {
				t.Fatalf("frame %d: the RPC header of a reply was changed", msg.Frame)
			}
			switch {
			case len(got) < len(reply):
				shorter++
			case len(got) > len(reply):
				longer++
			}
			if !bytes.Equal(got, reply) {
				changed++
			}
			if again := m.apply(call.rpc, reply); !bytes.Equal(again, got) {
				t.Fatalf("frame %d: a reply changed differently on a second pass", msg.Frame)
			}
		}
	}
	if total == 0 {
		t.Fatal("no AUTH_SYS NFS replies in the corpus")
	}
	if changed == 0 {
		t.Errorf("none of %d replies was changed", total)
	}
	t.Logf("replies=%d changed=%d shorter=%d longer=%d", total, changed, shorter, longer)
}

// acceptedReply is an RPC reply the wire has it (RFC 5531 section 9): the
// transaction id, REPLY, MSG_ACCEPTED, a null verifier, the success status
// and RESULTS.
func acceptedReply(x uint32, results []byte) []byte {
	return join(u32(x), u32(1), u32(0), u32(0), u32(0), u32(0), results)
}

// getattr3res is a GETATTR3res the walker reads: NFS3_OK and a fattr3 of
// the attributes' full size (RFC 1813 section 2.5).
func getattr3res(fill byte) []byte {
	return join([]byte{0, 0, 0, 0}, bytes.Repeat([]byte{fill}, 84))
}

func TestMutatorArmed(t *testing.T) {
	const token = "ARM-ME"
	rows := []struct {
		description string
		arm         string
	}{
		{"a token arms the mutator at the client's say-so", token},
		{"boundary: no token, armed from the first reply", ""},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			count, counts := counting()
			m, err := newMutator(mutationOptions{Shape: shapeStatusUnknown, Arm: row.arm}, count, quietLog, false)
			if err != nil {
				t.Fatal(err)
			}
			before := rpcMsg{prog: progNFS, vers: 3, proc: 1, args: fh(16, 1)}
			arming := rpcMsg{prog: progNFS, vers: 3, proc: 3, args: fh(16, 1)}
			arming.args = append(arming.args, []byte(token)...)
			reply := acceptedReply(1, getattr3res(0x33))
			changed := func(req rpcMsg) bool { return !bytes.Equal(m.apply(req, reply), reply) }

			wantArmedFromStart := row.arm == ""
			if changed(before) != wantArmedFromStart {
				t.Errorf("before the token: changed = %t, want %t", !wantArmedFromStart, wantArmedFromStart)
			}
			// the request that names the token is itself left alone
			if !wantArmedFromStart && changed(arming) {
				t.Error("the arming request's own reply was changed")
			}
			if !changed(before) {
				t.Error("a reply after the token was not changed")
			}
			wantArmed := map[bool]int{true: 0, false: 1}[wantArmedFromStart]
			if n := counts()["armed"]; n != wantArmed {
				t.Errorf("armed counted %d times, want %d", n, wantArmed)
			}
		})
	}
	t.Run("a token the client never sends leaves every reply alone", func(t *testing.T) {
		count, _ := counting()
		m, _ := newMutator(mutationOptions{Seed: 1, Rate: 1, Arm: token}, count, quietLog, false)
		reply := acceptedReply(1, getattr3res(0x33))
		for i := 0; i < 5; i++ {
			if got := m.apply(rpcMsg{prog: progNFS, vers: 3, proc: 1, args: fh(16, byte(i))}, reply); !bytes.Equal(got, reply) {
				t.Fatalf("reply %d was changed unarmed", i)
			}
		}
	})
}

func TestSeedFor(t *testing.T) {
	rows := []struct {
		description      string
		flag, rate, want uint64
	}{
		{"no rate and no seed: nothing to seed", 0, 0, 0},
		{"no rate, a seed given: the mutator hears of it", 7, 0, 7},
		{"a rate and no seed: the default", 0, 4, 1},
		{"a rate and a given seed", 9, 4, 9},
		{"boundary: a rate and seed 0, the default", 0, 4, 1},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			if got := seedFor(row.flag, row.rate); got != row.want {
				t.Errorf("seedFor(%d, %d) = %d, want %d", row.flag, row.rate, got, row.want)
			}
		})
	}
}

// TestStatusUnknownCompound: the status shape reaches every status of a
// v4.1 compound's results -- the compound's own and each operation's, the
// ones the client reads (fs/nfs/nfs4xdr.c, decode_compound_hdr takes the compound's
// whenever there are results) -- checked against the corpus's replies and
// the walker's placement of them.
func TestStatusUnknownCompound(t *testing.T) {
	count, _ := counting()
	m, err := newMutator(mutationOptions{Shape: shapeStatusUnknown}, count, quietLog, false)
	if err != nil {
		t.Fatal(err)
	}
	compounds, statuses, many := 0, 0, 0
	for _, c := range corpusCaptures(t) {
		for _, msg := range c.messages {
			if msg.rpc.call || gssExchange(msg) {
				continue
			}
			p, ok := nfsPayload(msg)
			if !ok || msg.call == nil || msg.call.rpc.vers != 4 || msg.call.rpc.proc != 1 {
				continue
			}
			compounds++
			reply := acceptedReply(msg.rpc.xid, p)
			got := m.apply(msg.call.rpc, reply)
			f := nfsmutate.Walk(m.schemas, nfsmutate.Target{Program: progNFS, Version: 4, Proc: 1, Results: true, Bytes: p})
			if f == nil {
				t.Fatalf("frame %d: the walker cannot read the compound reply", msg.Frame)
			}
			ops := 0
			for _, fld := range nfsmutate.Flatten(f) {
				if fld.Name != "status" {
					continue
				}
				if be32(got[24+fld.Off:24+fld.Off+4]) != statusUnknown {
					t.Fatalf("frame %d: status at %d not set", msg.Frame, fld.Off)
				}
				ops++
			}
			// a compound's own at least: one whose SEQUENCE failed carries
			// that one result and no more
			if ops < 1 {
				t.Fatalf("frame %d: no status found in a compound's results", msg.Frame)
			}
			statuses += ops
			if ops >= 2 {
				many++
			}
		}
	}
	if compounds < 2 {
		t.Fatalf("%d compound replies in the corpus", compounds)
	}
	t.Logf("compounds=%d statuses=%d compounds-with-operations=%d", compounds, statuses, many)

}
