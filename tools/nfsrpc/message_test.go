package nfsrpc

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// hx turns spaced hex into bytes, so a row states the wire as it reads. It
// panics on hex that does not parse: a row's text is fixed at compile time.
func hx(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic("bad hex in a test row: " + err.Error())
	}
	return b
}

func TestMarshalCall(t *testing.T) {
	root := Sys(0x2a, "cap", 0, 0, 0)
	rows := []struct {
		description string
		call        Call
		xid         uint32
		expected    string
	}{
		{
			"NULL with AUTH_NONE: the header, an empty credential, an empty verifier",
			Call{Program: 100000, Version: 3},
			0x11223344,
			"11223344 00000000 00000002 000186a0 00000003 00000000" +
				" 00000000 00000000 00000000 00000000",
		},
		{
			"AUTH_SYS with a machinename of three letters and one gid",
			Call{Program: 100003, Version: 3, Proc: 1, Auth: root},
			1,
			"00000001 00000000 00000002 000186a3 00000003 00000001" +
				" 00000001 0000001c 0000002a 00000003 63617000 00000000 00000000 00000001 00000000" +
				" 00000000 00000000",
		},
		{
			"AUTH_SYS with a machinename of four letters takes no padding, and no gids are still counted",
			Call{Auth: Sys(7, "nfs1", 1000, 2000)},
			0xffffffff,
			"ffffffff 00000000 00000002 00000000 00000000 00000000" +
				" 00000001 00000018 00000007 00000004 6e667331 000003e8 000007d0 00000000" +
				" 00000000 00000000",
		},
		{
			"boundary: AUTH_SYS with the sixteen gids the credential allows",
			Call{Auth: Sys(1, "x", 1, 1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)},
			5,
			"00000005 00000000 00000002 00000000 00000000 00000000" +
				" 00000001 00000058 00000001 00000001 78000000 00000001 00000001 00000010" +
				" 00000000 00000001 00000002 00000003 00000004 00000005 00000006 00000007" +
				" 00000008 00000009 0000000a 0000000b 0000000c 0000000d 0000000e 0000000f" +
				" 00000000 00000000",
		},
		{
			"the arguments follow the header as they are, padded or not",
			Call{Auth: root, Args: []byte{1, 2, 3, 4, 5}},
			9,
			"00000009 00000000 00000002 00000000 00000000 00000000" +
				" 00000001 0000001c 0000002a 00000003 63617000 00000000 00000000 00000001 00000000" +
				" 00000000 00000000 0102030405",
		},
		{
			"corner: a flavor that is neither of the two carries no body",
			Call{Auth: Credential{Flavor: 6}},
			0,
			"00000000 00000000 00000002 00000000 00000000 00000000" +
				" 00000006 00000000 00000000 00000000",
		},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			got := row.call.Marshal(row.xid)
			if want := hx(row.expected); !bytes.Equal(got, want) {
				t.Errorf("marshal = %x, want %x", got, want)
			}
		})
	}
}

func TestParseReply(t *testing.T) {
	header := "0a0b0c0d 00000001 00000000 00000000 00000000 "
	rows := []struct {
		description string
		wire        string
		expected    Reply
		wantErr     bool
	}{
		{
			"accepted, with results",
			header + "00000000 00000001deadbeef",
			Reply{XID: 0x0a0b0c0d, Accepted: true, Results: hx("00000001deadbeef")},
			false,
		},
		{
			"boundary: accepted, the shortest reply a success can be, with no results",
			header + "00000000",
			Reply{XID: 0x0a0b0c0d, Accepted: true, Results: []byte{}},
			false,
		},
		{
			"accepted, the arguments were garbage, and nothing follows",
			header + "00000004",
			Reply{XID: 0x0a0b0c0d, Accepted: true, AcceptStat: GarbageArgs},
			false,
		},
		{
			"accepted, the program is unavailable",
			header + "00000001",
			Reply{XID: 0x0a0b0c0d, Accepted: true, AcceptStat: ProgUnavail},
			false,
		},
		{
			"accepted, the program has other versions",
			header + "00000002 00000003 00000004",
			Reply{XID: 0x0a0b0c0d, Accepted: true, AcceptStat: ProgMismatch, Low: 3, High: 4},
			false,
		},
		{
			"accepted, the procedure is unavailable",
			header + "00000003",
			Reply{XID: 0x0a0b0c0d, Accepted: true, AcceptStat: ProcUnavail},
			false,
		},
		{
			"accepted under RPCSEC_GSS: the verifier has a checksum before the status",
			"0a0b0c0d 00000001 00000000 00000006 00000010" + strings.Repeat("ab", 16) +
				" 00000000 00000001deadbeef",
			Reply{XID: 0x0a0b0c0d, Accepted: true, Results: hx("00000001deadbeef")},
			false,
		},
		{
			"corner: a verifier whose body is padded to a word",
			"0a0b0c0d 00000001 00000000 00000006 00000013" + strings.Repeat("cd", 19) +
				"00" + " 00000003",
			Reply{XID: 0x0a0b0c0d, Accepted: true, AcceptStat: ProcUnavail},
			false,
		},
		{
			"corner: results that are not a whole number of words are kept as they are",
			header + "00000000 010203",
			Reply{XID: 0x0a0b0c0d, Accepted: true, Results: []byte{1, 2, 3}},
			false,
		},
		{
			"denied, the server speaks another RPC version",
			"00000001 00000001 00000001 00000000 00000002 00000002",
			Reply{XID: 1, Denied: true, RejectStat: RPCMismatch, Low: 2, High: 2},
			false,
		},
		{
			"denied, the credential was refused",
			"00000001 00000001 00000001 00000001 00000001",
			Reply{XID: 1, Denied: true, RejectStat: AuthError, AuthStat: AuthBadcred},
			false,
		},
		{
			"denied, the credential is too weak for the procedure",
			"00000001 00000001 00000001 00000001 00000005",
			Reply{XID: 1, Denied: true, RejectStat: AuthError, AuthStat: AuthTooweak},
			false,
		},
		{"negative: too short to be a reply",
			"0a0b0c0d 00000001 00000000 00000000 00000000 0000", Reply{}, true},
		{"negative: a call, not a reply",
			"0a0b0c0d 00000000 00000000 00000000 00000000 00000000", Reply{}, true},
		{"negative: neither accepted nor denied",
			"0a0b0c0d 00000001 00000007 00000000 00000000 00000000", Reply{}, true},
		{"negative: a verifier that runs past the reply",
			"0a0b0c0d 00000001 00000000 00000000 00000064 00000000", Reply{}, true},
		{"negative: a verifier body without its three padding bytes",
			"0a0b0c0d 00000001 00000000 00000000 00000001 ff", Reply{}, true},
		{"negative: a verifier body with only one of its two padding bytes",
			"0a0b0c0d 00000001 00000000 00000000 00000002 ffff00", Reply{}, true},
		{"negative: a verifier body without its one padding byte",
			"0a0b0c0d 00000001 00000000 00000000 00000003 ffffff", Reply{}, true},
		{"negative: a verifier header cut short",
			"0a0b0c0d 00000001 00000000 00000000 0000", Reply{}, true},
		{"negative: bytes after an error status",
			header + "00000004 00000000", Reply{}, true},
		{"negative: a program mismatch with one version",
			header + "00000002 00000003", Reply{}, true},
		{"negative: an RPC mismatch with no versions",
			"0a0b0c0d 00000001 00000001 00000000", Reply{}, true},
		{"negative: an authentication error with no status",
			"0a0b0c0d 00000001 00000001 00000001", Reply{}, true},
		{"negative: a reject_stat the protocol does not have",
			"0a0b0c0d 00000001 00000001 00000007 00000000", Reply{}, true},
		{"negative: a denied reply cut before its status",
			"0a0b0c0d 00000001 00000001 0000", Reply{}, true},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			got, err := ParseReply(hx(row.wire))
			if row.wantErr {
				if !errors.Is(err, ErrMessage) {
					t.Fatalf("error = %v, want ErrMessage", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !got.equal(row.expected) {
				t.Errorf("reply = %+v, want %+v", got, row.expected)
			}
		})
	}
}

// equal says whether R and W are the same reply, results included in their
// presence.
func (r Reply) equal(w Reply) bool {
	return r.XID == w.XID && r.Accepted == w.Accepted && r.AcceptStat == w.AcceptStat &&
		r.Low == w.Low && r.High == w.High && r.Denied == w.Denied &&
		r.RejectStat == w.RejectStat && r.AuthStat == w.AuthStat &&
		bytes.Equal(r.Results, w.Results) && (r.Results == nil) == (w.Results == nil)
}

func TestParseCall(t *testing.T) {
	rows := []struct {
		description string
		wire        string
		xid         uint32
		expected    WireCall
		wantErr     bool
		// again is the wire the call is sent again as, when its verifier was
		// not AUTH_NONE; else the wire it came from.
		again string
	}{
		{
			"an AUTH_SYS call with its arguments",
			"11223344 00000000 00000002 000186a3 00000003 00000001" +
				" 00000001 0000001c 0000002a 00000003 63617000 00000000 00000000 00000001 00000000" +
				" 00000000 00000000 0000000401020304",
			0x11223344,
			WireCall{Program: 100003, Version: 3, Proc: 1, Flavor: AuthSys,
				Credential: hx("0000002a 00000003 63617000 00000000 00000000 00000001 00000000"),
				Args:       hx("0000000401020304")},
			false,
			"",
		},
		{
			"boundary: an AUTH_NONE call of the NULL procedure, with no arguments",
			"00000009 00000000 00000002 00000064 00000002 00000000 00000000 00000000 00000000 00000000",
			9,
			WireCall{Program: 100, Version: 2},
			false,
			"",
		},
		{
			"corner: a verifier with a body is skipped, not read",
			"00000001 00000000 00000002 00000064 00000002 00000000 00000000 00000000 00000007 00000005 aabbccddee000000" +
				" 00000001",
			1,
			WireCall{Program: 100, Version: 2, Args: hx("00000001")},
			false,
			"00000001 00000000 00000002 00000064 00000002 00000000 00000000 00000000 00000000 00000000 00000001",
		},
		{"negative: shorter than a call's header", "00000001 00000000 00000002 00000064 00000002", 0, WireCall{}, true, ""},
		{"negative: a reply, not a call", "00000001 00000001 00000000 00000000 00000000 00000000 00000000", 0, WireCall{}, true, ""},
		{"negative: RPC version 3", "00000001 00000000 00000003 00000064 00000002 00000000 00000000 00000000 00000000 00000000", 0, WireCall{}, true, ""},
		{"negative: a credential that runs past the call",
			"00000001 00000000 00000002 00000064 00000002 00000000 00000001 00000040 00", 0, WireCall{}, true, ""},
		{"negative: a credential body without its padding bytes",
			"00000001 00000000 00000002 00000064 00000002 00000000 00000001 00000001 ff", 0, WireCall{}, true, ""},
		{"negative: a verifier that runs past the call",
			"00000001 00000000 00000002 00000064 00000002 00000000 00000000 00000000 00000001 00000008 0000", 0, WireCall{}, true, ""},
		{"negative: a verifier body without its padding bytes",
			"00000001 00000000 00000002 00000064 00000002 00000000 00000000 00000000 00000001 00000001 ff", 0, WireCall{}, true, ""},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			xid, got, err := ParseCall(hx(row.wire))
			if row.wantErr {
				if !errors.Is(err, ErrMessage) {
					t.Fatalf("error = %v, want ErrMessage", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := row.expected
			if xid != row.xid || got.Program != want.Program || got.Version != want.Version || got.Proc != want.Proc ||
				got.Flavor != want.Flavor || !bytes.Equal(got.Credential, want.Credential) || !bytes.Equal(got.Args, want.Args) {
				t.Errorf("call = xid %#x %+v, want xid %#x %+v", xid, got, row.xid, want)
			}
			// and what is parsed is what is sent again — with the verifier
			// the client writes, AUTH_NONE's
			wantAgain := row.wire
			if row.again != "" {
				wantAgain = row.again
			}
			if again := MarshalWire(xid, got); !bytes.Equal(again, hx(wantAgain)) {
				t.Errorf("sent again = %x, want %x", again, hx(wantAgain))
			}
		})
	}
}
