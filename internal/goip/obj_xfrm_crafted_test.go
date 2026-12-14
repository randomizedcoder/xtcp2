package goip

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tdXfrmCrafted is the crafted XFRM corpus: messages no stock kernel sends,
// hand-built to walk `ip xfrm monitor file`'s printers over the replies its
// captures never held — attributes truncated, lengths lying, widths short.
// The same files ran through `ip xfrm monitor file` first, iproute2 7.2.0 on
// the recording host; the printers there are byte for byte ip's at d7e038f9,
// the two trees differing only in the cpu-acquire policy flag.
const tdXfrmCrafted = "testdata/xfrm-crafted"

// TestXfrmMonitorCrafted replays the crafted corpus through
// `goip xfrm monitor file`, one message per file, and pins what each side
// prints. Where ip reads past a lying length — a key, a bitmap, a context —
// and prints what it finds, goip refuses the attribute, one line on stderr,
// the walk going on as ip's does; where ip's printers read a struct with no
// length check at all, the NEWAE and MAPPING events, goip ends the walk.
//
// go test ./internal/goip/ -run TestXfrmMonitorCrafted
func TestXfrmMonitorCrafted(t *testing.T) {
	tests := []struct {
		description string
		row         string // tdXfrmCrafted/ROW.bin
		nokeys      bool
		stats       bool   // -s
		expected    string // stdout
		errOut      string // stderr, the refusals' one line
		text        string // in the error, for a walk that ended
	}{
		{description: "positive: a NEWSA with an auth-trunc key, its first 4 key bytes in hex",
			row: "newsa-auth",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 4660 mode ro\n" +
				"\treplay-window 64 \n\tauth-trunc hmac(sha256) 0x01020304 128\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: the same under -s, seq 255 printed 0x00000255, decimal digits under " +
			"an 0x prefix as ip's %08u has them, beside spi's hex", row: "newsa-seq-255", stats: true,
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100(256) reqid 1(0x00000001) mode ro\n" +
				"\treplay-window 32 seq 0x00000255 flag  (0x00000000)\n" +
				"\tauth-trunc hmac(sha256) 0x01020304 (32 bits) 128\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 uid 0\n\tlifetime config:\n" +
				"\t  limit: soft (INF)(bytes), hard (INF)(bytes)\n" +
				"\t  limit: soft (INF)(packets), hard (INF)(packets)\n" +
				"\t  expire add: soft 18446744073709551615(sec), hard 18446744073709551615(sec)\n" +
				"\t  expire use: soft 18446744073709551615(sec), hard 18446744073709551615(sec)\n" +
				"\tlifetime current:\n\t  1(bytes), 2(packets)\n\t  add - use -\n" +
				"\tstats:\n\t  replay-window 0 replay 0 failed 0\n"},
		{description: "positive: an EXPIRE event, its state and hard 1", row: "expire-hard",
			expected: "Expired src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n\thard 1\n"},
		{description: "positive: mark, output-mark and its mask", row: "marks",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tmark 0x1234/0xffff output-mark 0x5678/0xff\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: if_id, tfcpad, dir and pcpu-num", row: "tail-attrs",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tif_id 0x77\n\ttfcpad 42\n\tdir in\n\tpcpu-num 3\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: the anti-replay context", row: "replay-val",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tanti-replay context: seq 0x22, oseq 0x11, bitmap 0xa5a5a5a5\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: coa and lastused", row: "coa-lastused",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tcoa 192.0.2.9\n\tlastused 2023-11-14 14:13:20\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: a security context", row: "secctx",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n" +
				"\tsecurity context system_u:system_r:xfrm_t:s0 \n"},
		{description: "boundary: an aead with alg_key_len 0, no key, two spaces before its icv len",
			row: "aead-keylen0",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\taead rfc4106(gcm(aes))  64\n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: an aead with 16 key bits", row: "aead-keylen16",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\taead rfc4106(gcm(aes)) 0x0102 64\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "boundary: an esn context with bmp_len 0, no bitmap", row: "esn-bmplen0",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tanti-replay esn context:\n" +
				"\t seq-hi 0x0, seq 0x0, oseq-hi 0x0, oseq 0x0\n\t replay_window 32, bitmap-length 0\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "positive: an esn context with 4 bitmap words, printed backwards, 8 a line",
			row: "esn-bmplen4",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 flag esn\n\tanti-replay esn context:\n" +
				"\t seq-hi 0xa, seq 0x8, oseq-hi 0x9, oseq 0x7\n\t replay_window 32, bitmap-length 4\n" +
				"\t ddeeff00 99aabbcc 55667788 11223344 \n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: SA_DIR 0, a value the kernel's own policy refuses, prints \"other (0)\"",
			row: "sadir0",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tdir other (0)\n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: SA_DIR 255 prints \"other (255)\"", row: "sadir255",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tdir other (255)\n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: alg_trunc_len 0xffffffff prints -1, %d on an unsigned int",
			row: "authtrunc-trunc-neg",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tauth-trunc cmac(aes) 0x0102 -1\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: mode 5, iptfs, prints the bare number, and the iptfs attributes " +
			"themselves print nowhere", row: "unprinted-attrs",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode 5\n" +
				"\treplay-window 32 \n\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: nokeys does not hide the SA event's key, ip threading nokeys only " +
			"to the report printer; goip prints it as ip does", row: "newsa-auth", nokeys: true,
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 4660 mode ro\n" +
				"\treplay-window 64 \n\tauth-trunc hmac(sha256) 0x01020304 128\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n"},
		{description: "corner: an unknown message, its length in decimal, %08d, beside type and " +
			"flags in hex", row: "unknown-getsadinfo",
			expected: "Unknown message: 00000020 0x00000023 0x00000000\n"},
		{description: "positive: a policy", row: "newpolicy",
			expected: "src 10.0.0.1/32 dst 10.0.0.2/32 \n\tdir in priority 100 \n"},
		{description: "positive: the default policies", row: "getdefault",
			expected: "Default policies:\n in:  block\n fwd: unspec\n out: unspec\n"},
		{description: "negative: a DELSA with no XFRMA_SA, the diagnostic's own name on stderr, " +
			"\"Deleted \" on stdout and the walk going on", row: "delsa-no-sa", expected: "Deleted ",
			errOut: "Buggy XFRM_MSG_DELSA: no XFRMA_SA\n"},
		{description: "negative: a DELSA with a 100-byte XFRMA_SA: ip prints \"Deleted \" then the " +
			"policy path's diagnostic, DELPOLICY of XFRMA_POLICY; goip refuses the attribute",
			row: "delsa-short-sa", expected: "",
			errOut: "xtcpnl: malformed xfrm attribute: 6 is 100 bytes, under 224\n"},
		{description: "negative: a NEWSA 8 bytes short, BUG on stderr and the walk going on",
			row: "newsa-len-short", expected: "", errOut: "BUG: wrong nlmsg len -8\n"},
		{description: "negative: a GETDEFAULT 2 bytes short, BUG on stderr and the walk going on",
			row: "getdefault-short", expected: "",
			errOut: "BUG: short nlmsg len 18 (expect 20) for XFRM_MSG_GETDEFAULT\n"},
		{description: "corner: a 3-byte XFRMA_ENCAP: ip prints encap (ERROR truncated) and returns, " +
			"dropping the if_id after it; goip refuses the attribute", row: "encap-short-skips",
			expected: "", errOut: "xtcpnl: malformed xfrm attribute: 4 is 3 bytes, under 24\n"},
		{description: "corner: an aead with alg_key_len 16 and no key bytes: ip reads past the " +
			"attribute and prints 0x0000; goip refuses it", row: "aead-keylen16-nokey",
			expected: "", errOut: "xtcpnl: malformed xfrm attribute: 18 holds 0 key bytes of 2\n"},
		{description: "corner: an aead with alg_key_len 0x7ffffff8: ip's alloca of a quarter " +
			"gigabyte crashes it, rc 139; goip refuses it", row: "aead-keylen-huge",
			expected: "", errOut: "xtcpnl: malformed xfrm attribute: 18 holds 0 key bytes of 268435455\n"},
		{description: "corner: an esn context with bmp_len 1000 and no bitmap: ip reads 4000 bytes " +
			"past the attribute, 125 lines of zeros; goip refuses it", row: "esn-bmplen1000",
			expected: "", errOut: "xtcpnl: malformed xfrm attribute: 23 holds 0 bytes of bitmap, under 1000 words\n"},
		{description: "corner: a sec_ctx whose ctx_len is 100 over 3 bytes: ip prints abc, read " +
			"past the attribute; goip refuses the SA and prints the next, its key whole",
			row: "secctx-ctxlen100",
			expected: "src 10.0.0.1 dst 10.0.0.2\n\tproto esp spi 0x00000100 reqid 1 mode ro\n" +
				"\treplay-window 32 \n\tauth-trunc hmac(sha256) 0x01020304 128\n" +
				"\tsel src 10.0.0.1/32 dst 10.0.0.2/32 \n",
			errOut: "xtcpnl: malformed xfrm attribute: 8 holds 3 context bytes of 100\n"},
		{description: "corner: an acquire with a 2-byte XFRMA_POLICY_TYPE: ip prints ptype " +
			"(ERROR truncated)9, the type read anyway, and goes on; goip refuses it",
			row: "acquire-ptype-short", expected: "",
			errOut: "xtcpnl: malformed xfrm attribute: 16 is 2 bytes, under 6\n"},
		{description: "corner: a FLUSHPOLICY with a 1-byte XFRMA_POLICY_TYPE: ip prints ptype " +
			"(ERROR truncated)sub, the type read anyway; goip refuses it",
			row: "fluspolicy-ptype-short", expected: "",
			errOut: "xtcpnl: malformed xfrm attribute: 16 is 1 bytes, under 6\n"},
		{description: "corner: a 2-byte XFRMA_SA_EXTRA_FLAGS read as a u32 under -s: ip prints the " +
			"two bytes past it as extra_flag 4; goip refuses it", row: "extraflags-short", stats: true,
			expected: "", errOut: "xtcpnl: malformed xfrm attribute: 24 needs 4 bytes, has 2\n"},
		{description: "negative: a NEWAE 8 bytes of a 48-byte struct, ip's printer reading it with " +
			"no length check at all; goip ends the walk", row: "newae-short", expected: "",
			text: "an async event"},
		{description: "negative: a MAPPING 8 bytes of a 64-byte struct, the same; goip ends the walk",
			row: "mapping-short", expected: "", text: "a mapping change"},
	}
	// ip printed lastused in the recording host's zone, PST (1700000000 is
	// 22:13:20 UTC); goip formats in time.Local, so pin it rather than
	// read the zone of whatever host runs the test (the nix sandbox is UTC).
	prevLocal := time.Local
	time.Local = time.FixedZone("PST", -8*60*60)
	t.Cleanup(func() { time.Local = prevLocal })
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			args := "monitor"
			if tc.nokeys {
				args += " nokeys"
			}
			stats := 0
			if tc.stats {
				stats = 1
			}
			r := xfrmMonRun(&xfrmMonFake{}, 0, stats, false, false,
				args+" file "+filepath.Join(tdXfrmCrafted, tc.row+".bin"))
			if tc.text == "" && r.err != nil {
				t.Fatalf("err %v, want none", r.err)
			}
			if tc.text != "" {
				if r.err == nil || !strings.Contains(r.err.Error(), tc.text) {
					t.Fatalf("err %v, want one holding %q", r.err, tc.text)
				}
			}
			if r.stdout != tc.expected {
				t.Errorf("stdout %q, want %q", r.stdout, tc.expected)
			}
			if r.stderr != tc.errOut {
				t.Errorf("stderr %q, want %q", r.stderr, tc.errOut)
			}
		})
	}
}
