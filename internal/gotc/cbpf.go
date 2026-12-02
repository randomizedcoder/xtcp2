//go:build gotc_write

package gotc

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// lib/bpf_legacy.c's parse side at iproute2 v7.2.0, shared by m_bpf.c and
// f_bpf.c: bpf_do_parse's mode words, bpf_ops_parse and bpf_parse_string
// (the bytecode text and the bytecode-file reader). cBPF only: an eBPF
// program reaches bpf(2), libbpf or the ELF loader, and gotc refuses it by
// name where tc would first touch them.

// bpfMode is enum bpf_mode; a zeroed bpf_cfg_in is cbpfBytecode.
type bpfMode int

// The bpf_mode values.
const (
	cbpfBytecode bpfMode = iota
	cbpfFile
	ebpfObject
	ebpfPinned
)

// bpfMaxInsns is BPF_MAXINSNS.
const bpfMaxInsns = 4096

// bpfFileBuf is bpf_parse_string's buffer, sizeof("4096,") + BPF_MAXINSNS
// * sizeof("65535 255 255 4294967295,"): a file whose reduced text fills it
// is -E2BIG.
const bpfFileBuf = len("4096,") + 1 + bpfMaxInsns*(len("65535 255 255 4294967295,")+1)

// errEbpf is gotc's refusal of an eBPF program.
var errEbpf = fmt.Errorf("%w: eBPF program via bpf(2)", errNotImplemented)

// bpfCfg is what bpf_cfg_in carries from the parse to the load.
type bpfCfg struct {
	mode  bpfMode
	insns []xtcpnl.TcBpfInsn // opcodes[:n_opcodes]
}

// opsLen is n_opcodes, a u16 attribute (at most BPF_MAXINSNS).
func (c *bpfCfg) opsLen() []byte {
	n, _ := cint.U16(len(c.insns))
	return binary.LittleEndian.AppendUint16(nil, n)
}

// opsBytes is the opcodes, struct sock_filter each.
func (c *bpfCfg) opsBytes() []byte {
	b := make([]byte, 0, len(c.insns)*xtcpnl.TcBpfInsnSizeCst)
	for _, x := range c.insns {
		b = x.Append(b)
	}
	return b
}

// load is bpf_load_common's bpf_do_load: an object file is the ELF loader
// and bpf(2), refused; a cBPF program is then cbpf_cb, which the caller
// writes.
func (c *bpfCfg) load() error {
	if c.mode == ebpfObject {
		return errEbpf
	}
	return nil
}

// bpfDoParse is bpf_do_parse with both callers' opt_tbl (cbpf_cb and
// ebpf_cb set) and a prog type that is not BPF_PROG_TYPE_UNSPEC, so no
// `type` word is read; both types may export to a UDS. args starts at the
// mode word. rest is cfg->argv, the last word it took; ok false is its
// negative return, after any message of its own. A pinned program is
// bpf_obj_pinned's bpf(2), refused.
func (r *runner) bpfDoParse(args []string, cfg *bpfCfg) (rest []string, ok bool, err error) {
	w := args[0]
	switch {
	case matches(w, "bytecode") || w == "bc":
		cfg.mode = cbpfBytecode
	case matches(w, "bytecode-file") || w == "bcf":
		cfg.mode = cbpfFile
	case matches(w, "object-file") || w == "obj":
		cfg.mode = ebpfObject
	case matches(w, "object-pinned") || matches(w, "pinned") || matches(w, "fd"):
		cfg.mode = ebpfPinned
	default:
		r.errf("What mode is \"%s\"?\n", w)
		return nil, false, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err
	}
	if cfg.mode == ebpfObject || cfg.mode == ebpfPinned {
		if args, err = r.bpfEbpfWords(args); err != nil {
			return nil, false, err
		}
		if cfg.mode == ebpfPinned {
			return nil, false, errEbpf
		}
		return args, true, nil
	}
	insns, good := r.bpfOpsParse(args[0], cfg.mode == cbpfFile)
	if !good {
		return nil, false, nil
	}
	cfg.insns = insns
	return args, true, nil
}

// bpfEbpfWords is bpf_do_parse's eBPF arm after NEXT_ARG: FILE, then
// section, program, export (unless $TC_BPF_UDS is set) and verbose, each
// optional and in that order, then PREV_ARG. args starts at FILE; the
// result is the last word taken.
func (r *runner) bpfEbpfWords(args []string) ([]string, error) {
	i := 1 // NEXT_ARG_FWD past FILE
	var err error
	opt := func(match bool) error {
		if !match {
			return nil
		}
		if _, err = r.nextArg(args[i:]); err != nil {
			return err
		}
		i += 2
		return nil
	}
	if err = opt(i < len(args) && matches(args[i], "section")); err != nil {
		return nil, err
	}
	if err = opt(i < len(args) && args[i] == "program"); err != nil {
		return nil, err
	}
	_, uds := os.LookupEnv("TC_BPF_UDS")
	if err = opt(i < len(args) && !uds && matches(args[i], "export")); err != nil {
		return nil, err
	}
	if i < len(args) && matches(args[i], "verbose") {
		i++
	}
	return args[i-1:], nil // PREV_ARG
}

// bpfOpsParse is bpf_ops_parse on arg, the text or (fromFile) its file:
// the program, or false after any message of its own (bpf_len 0 or past
// BPF_MAXINSNS and a bad header are silent, W308).
func (r *runner) bpfOpsParse(arg string, fromFile bool) ([]xtcpnl.TcBpfInsn, bool) {
	s := cstr(arg)
	if fromFile {
		var ok bool
		if s, ok = r.bpfReadFile(s); !ok {
			return nil, false
		}
	}
	n, rest, ok := scanfU16(s) // "%hu%c"
	if !ok || rest == "" || rest[0] != ',' {
		return nil, false
	}
	if n == 0 || n > bpfMaxInsns {
		return nil, false
	}
	insns := make([]xtcpnl.TcBpfInsn, 0, n)
	tok := s
	for {
		c := strings.IndexByte(tok, ',')
		if c < 0 || c+1 == len(tok) {
			break
		}
		tok = tok[c+1:]
		if len(insns) >= int(n) {
			r.errf("Real program length exceeds encoded length parameter!\n")
			return nil, false
		}
		x, good := scanfInsn(tok)
		if !good {
			r.errf("Error at instruction %d!\n", len(insns))
			return nil, false
		}
		insns = append(insns, x)
	}
	if len(insns) != int(n) {
		r.errf("Parsed program length is less than encoded length parameter!\n")
		return nil, false
	}
	return insns, true
}

// scanfInsn is sscanf(tok, "%hu %hhu %hhu %u,") == 4: what follows k is
// never looked at (W309), and each field wraps to its width.
func scanfInsn(tok string) (xtcpnl.TcBpfInsn, bool) {
	var x xtcpnl.TcBpfInsn
	var ok bool
	if x.Code, tok, ok = scanfU16(tok); !ok {
		return x, false
	}
	if x.Jt, tok, ok = scanfU8(tok); !ok {
		return x, false
	}
	if x.Jf, tok, ok = scanfU8(tok); !ok {
		return x, false
	}
	x.K, _, ok = scanfU32(tok)
	return x, ok
}

// scanfU32 is one glibc scanf %u conversion: leading space, a sign, then
// decimal digits as strtoul reads them (a minus negates, overflow is
// ULONG_MAX), cut to 32 bits; ok is false when no digit was read.
func scanfU32(s string) (uint32, string, bool) {
	v, rest, ok := strtoul(s, 10)
	return cint.Low32(v), rest, ok
}

// scanfU16 is scanfU32 for %hu: the low 16 bits.
func scanfU16(s string) (uint16, string, bool) {
	v, rest, ok := strtoul(s, 10)
	n, _ := cint.U16From64(v & math.MaxUint16)
	return n, rest, ok
}

// scanfU8 is scanfU32 for %hhu: the low 8 bits.
func scanfU8(s string) (uint8, string, bool) {
	v, rest, ok := strtoul(s, 10)
	n, _ := cint.U8From64(v & math.MaxUint8)
	return n, rest, ok
}

// bpfReadFile is bpf_parse_string's from_file arm: fopen and its perror,
// then the text with each newline a comma (one after a comma is dropped)
// and each run of blanks its first, up to the first NUL as sscanf sees it.
// A read error (a directory) or a reduced text that fills the buffer is
// -E2BIG, with no message (W311).
func (r *runner) bpfReadFile(name string) (string, bool) {
	f, err := os.Open(name)
	if err != nil {
		r.errf("Cannot fopen: %s\n", strerror(errnoOf(err)))
		return "", false
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && r.errOut == nil {
			r.errOut = cerr
		}
	}()
	return bpfReduce(bufio.NewReader(f))
}

// bpfReduce is bpf_parse_string's fgetc loop over br.
func bpfReduce(br io.ByteReader) (string, bool) {
	var b strings.Builder
	prev := byte(' ')
	for {
		c, err := br.ReadByte()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", false // !feof: the read failed
		}
		switch c {
		case '\n':
			if prev != ',' {
				b.WriteByte(',')
			}
			prev = ','
		case ' ', '\t':
			if prev != ' ' {
				b.WriteByte(c)
			}
			prev = ' '
		default:
			b.WriteByte(c)
			prev = c
		}
		if b.Len() == bpfFileBuf {
			return "", false // the loop breaks before EOF: !feof
		}
	}
	return cstr(b.String()), true
}
