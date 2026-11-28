//go:build gotc_write

package gotc

import (
	"fmt"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_ets.c ets_parse_opt and ets_parse_copt at iproute2 v7.2.0.

func (r *runner) etsExplain() {
	r.errf("Usage: ... ets [bands NUMBER] [strict NUMBER] [quanta Q1 Q2...] [priomap P1 P2...]\n")
}

// etsQuantum is parse_quantum: 0 is its failure, after the message.
func (r *runner) etsQuantum(a string) uint32 {
	q, ok := getUnsigned(a, 10)
	if !ok {
		r.errf("Illegal \"quanta\" element\n")
		return 0
	}
	if q == 0 {
		r.errf("\"quanta\" must be > 0\n")
	}
	return q
}

// etsNbands is parse_nbands.
func (r *runner) etsNbands(a, what string) (uint8, bool) {
	v, ok := getUnsigned(a, 10)
	if !ok {
		r.errf("Illegal \"%s\"\n", what)
		return 0, false
	}
	if v > xtcpnl.TcqEtsMaxBandsCst {
		r.errf("The number of \"%s\" must be <= %d\n", what, xtcpnl.TcqEtsMaxBandsCst)
		return 0, false
	}
	return uint8(v), true
}

// etsArgs is ets_parse_opt's locals.
type etsArgs struct {
	nbands, nstrict      uint8
	quantaMode, prioMode bool
	quanta               []uint32
	priomap              []uint8
}

// etsWord is one turn of ets_parse_opt's loop on a word that is not a
// keyword (or follows quanta/priomap): a quantum or a priomap band. A
// band is a u32 stored in a __u8, so 256 passes the bound check as 0
// (W27); a 17th quantum overruns tc's quanta[16] (W26): gotc refuses it.
func (r *runner) etsWord(e *etsArgs, a string) error {
	switch {
	case e.quantaMode:
		q := r.etsQuantum(a)
		if q == 0 {
			return errKindParse
		}
		if len(e.quanta) == xtcpnl.TcqEtsMaxBandsCst {
			return fmt.Errorf("%w: ets with more than %d quanta (tc writes past quanta[%d])",
				errNotImplemented, xtcpnl.TcqEtsMaxBandsCst, xtcpnl.TcqEtsMaxBandsCst)
		}
		e.quanta = append(e.quanta, q)
	case e.prioMode:
		band, ok := getUnsigned(a, 10)
		if !ok {
			r.errf("Illegal \"priomap\" element\n")
			return errKindParse
		}
		if len(e.priomap) > tcPrioMax {
			r.errf("\"priomap\" index cannot be higher than %d\n", tcPrioMax)
			return errKindParse
		}
		e.priomap = append(e.priomap, uint8(band&0xff))
	default:
		r.errf("What is \"%s\"?\n", a)
		r.etsExplain()
		return errKindParse
	}
	return nil
}

// parseEtsQopt is ets_parse_opt. The duplicate checks are on a nonzero
// count (W3).
func parseEtsQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	var e etsArgs
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		var err error
		switch a {
		case wordBands, "strict":
			if (a == wordBands && e.nbands != 0) || (a == "strict" && e.nstrict != 0) {
				r.errf("Duplicate \"%s\"\n", a)
				return nil, errKindParse
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			v, ok := r.etsNbands(args[0], a)
			if !ok {
				return nil, errKindParse
			}
			if a == wordBands {
				e.nbands = v
			} else {
				e.nstrict = v
			}
			e.prioMode, e.quantaMode = false, false
		case wordQuanta, wordPriomap:
			if (a == wordQuanta && len(e.quanta) != 0) || (a == wordPriomap && len(e.priomap) != 0) {
				r.errf("Duplicate \"%s\"\n", a)
				return nil, errKindParse
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			e.quantaMode, e.prioMode = a == wordQuanta, a == wordPriomap
			err = r.etsWord(&e, args[0])
		case helpWord:
			r.etsExplain()
			return nil, errKindParse
		default:
			err = r.etsWord(&e, a)
		}
		if err != nil {
			return nil, err
		}
	}
	if e.nbands == 0 {
		e.nbands = uint8(len(e.quanta)) + e.nstrict
	}
	if e.nbands == 0 {
		r.errf("One of \"bands\", \"quanta\" or \"strict\" needs to be specified\n")
		r.etsExplain()
		return nil, errKindParse
	}
	if int(e.nstrict)+len(e.quanta) > int(e.nbands) {
		r.errf("Not enough total bands to cover all the strict bands and quanta\n")
		r.etsExplain()
		return nil, errKindParse
	}
	for _, p := range e.priomap {
		if p >= e.nbands {
			r.errf("\"priomap\" element is out of bounds\n")
			return nil, errKindParse
		}
	}
	return e.attrs, nil
}

// attrs is ets_parse_opt's TCA_OPTIONS: flagged nests (K30), NBANDS as a
// u8, NSTRICT only when nonzero.
func (e *etsArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions | unix.NLA_F_NESTED)
	if err != nil {
		return err
	}
	if err := ab.PutU8(xtcpnl.TcaEtsNbands, e.nbands); err != nil {
		return err
	}
	if e.nstrict != 0 {
		if err := ab.PutU8(xtcpnl.TcaEtsNstrict, e.nstrict); err != nil {
			return err
		}
	}
	if len(e.quanta) != 0 {
		nest, err := ab.BeginNest(xtcpnl.TcaEtsQuanta | unix.NLA_F_NESTED)
		if err != nil {
			return err
		}
		for _, q := range e.quanta {
			if err := ab.PutU32(xtcpnl.TcaEtsQuantaBand, q); err != nil {
				return err
			}
		}
		if err := ab.EndNest(nest); err != nil {
			return err
		}
	}
	if len(e.priomap) != 0 {
		nest, err := ab.BeginNest(xtcpnl.TcaEtsPriomap | unix.NLA_F_NESTED)
		if err != nil {
			return err
		}
		for _, p := range e.priomap {
			if err := ab.PutU8(xtcpnl.TcaEtsPriomapBand, p); err != nil {
				return err
			}
		}
		if err := ab.EndNest(nest); err != nil {
			return err
		}
	}
	return ab.EndNest(tail)
}

// parseEtsCopt is ets_parse_copt: a flagged TCA_OPTIONS, with
// TCA_ETS_QUANTA_BAND when a quantum is given.
func parseEtsCopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	cexplain := func() { r.errf("Usage: ... ets [quantum Q1]\n") }
	var quantum uint32
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; a {
		case wordQuantum:
			if quantum != 0 {
				r.errf("Duplicate \"quantum\"\n")
				return nil, errKindParse
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if quantum = r.etsQuantum(args[0]); quantum == 0 {
				return nil, errKindParse
			}
		case helpWord:
			cexplain()
			return nil, errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			cexplain()
			return nil, errKindParse
		}
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		tail, err := ab.BeginNest(xtcpnl.TcaOptions | unix.NLA_F_NESTED)
		if err != nil {
			return err
		}
		if quantum != 0 {
			if err := ab.PutU32(xtcpnl.TcaEtsQuantaBand, quantum); err != nil {
				return err
			}
		}
		return ab.EndNest(tail)
	}, nil
}
