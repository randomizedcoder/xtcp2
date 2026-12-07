//go:build gobridge_write

package gobridge

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The fdb writes at iproute2 v7.2.0 (bridge/fdb.c): fdb add, append, replace
// (RTM_NEWNEIGH) and del (RTM_DELNEIGH), all fdb_modify (451-627), and fdb
// flush (RTM_DELNEIGH with NLM_F_BULK), fdb_flush (747-944). The leads are
// in upstream/iproute2-bridge-write.md, increment 29:
//   - fdb_modify's keywords are exact (dev, dst, nhid, port, vni, src_vni,
//     via, self, activity_notify, inactive, norefresh) or prefixes (master,
//     router, local, permanent, temp, static, dynamic, vlan, use,
//     extern_learn, sticky), tried in that order; any other word is the
//     address, `to` optional, a second one duparg2 "to" (B123), and a
//     prefix of help the usage. The states OR together, so order decides
//     (B124).
//   - vlan is atoi into a short, its duplicate test before NEXT_ARG: a
//     negative vid sends nothing and reads as unset (B114).
//   - dst is get_addr(preferred_family) and exits 1 (B121); via is
//     exit(nodev) and ends a -force batch, dev a return (B122); port is
//     strtoul then getservbyname (B119); nhid, port, via of 0 are not sent
//     (B120).
//   - fdb_flush's keywords are all exact; help swallows the next word
//     (B117); an unknown word prints a line, then the usage. brport and vlan
//     are shorts (B115, B116); dynamic's precedence never clears PERMANENT
//     (B118).

// servicesPath is the file getservbyname reads with nsswitch's files source.
const servicesPath = "/etc/services"

// wordVlanFdb is fdb_modify's and fdb_flush's vlan keyword.
const wordVlanFdb = "vlan"

// fdbAddrTo is the optional word before fdb_modify's address, and duparg2's key.
const fdbAddrTo = "to"

// fdbModify is fdb_modify; word is do_fdb's sub-command (a prefix of add,
// append, replace or delete, tried in that order), args what follows it.
func (r *runner) fdbModify(word string, args []string) error {
	cmd, nlFlags := uint16(unix.RTM_DELNEIGH), uint16(0)
	switch {
	case matches(word, "add"):
		cmd, nlFlags = unix.RTM_NEWNEIGH, unix.NLM_F_CREATE|unix.NLM_F_EXCL
	case matches(word, "append"):
		cmd, nlFlags = unix.RTM_NEWNEIGH, unix.NLM_F_CREATE|unix.NLM_F_APPEND
	case matches(word, "replace"):
		cmd, nlFlags = unix.RTM_NEWNEIGH, unix.NLM_F_CREATE|unix.NLM_F_REPLACE
	}
	a := fdbArgs{state: unix.NUD_NOARP, vni: ^uint64(0), srcVni: ^uint64(0), vid: -1}
	for i := 0; i < len(args); i++ {
		next, err := r.fdbModifyWord(&a, args, i)
		if err != nil {
			return err
		}
		i = next
	}
	if !a.haveDev || !a.haveAddr {
		r.errf("Device and address are required arguments.\n")
		return retCode(-1)
	}
	if a.nhid != 0 && (a.dstOK || a.port != 0 || a.vni != ^uint64(0)) {
		r.errf("dst, port, vni are mutually exclusive with nhid\n")
		return retCode(-1)
	}
	if a.flags&(unix.NTF_SELF|unix.NTF_MASTER) == 0 { // assume self
		a.flags |= unix.NTF_SELF
	}
	if a.state&(unix.NUD_PERMANENT|unix.NUD_REACHABLE) == 0 { // assume permanent
		a.state |= unix.NUD_PERMANENT
	}
	mac, ok := sscanfMAC(a.addr)
	if !ok {
		r.errf("Invalid mac address %s\n", a.addr)
		return retCode(-1)
	}
	m := a.modify(mac)
	idx, err := r.nameToIndex(a.dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		return r.nodev(a.dev)
	}
	m.Ifindex = cint.Int(idx)
	// fdb_add_ext_attrs runs after the dev lookup (fdb.c:620-621).
	if a.notify || a.inactive {
		m.HasNotify = true
		if a.notify {
			m.Notify |= fdbNotifyBit
		}
		if a.inactive {
			m.Notify |= fdbNotifyInactiveBit
		}
	}
	m.NoRefresh = a.norefresh
	return r.deliverWrite(xtcpnl.BuildBrFdbWriteRequest(m, cmd, nlFlags, r.nextSeq()))
}

// fdbArgs is fdb_modify's and fdb_flush's locals as their loops leave them.
type fdbArgs struct {
	dev, addr, brport            string
	haveDev, haveAddr, haveBrprt bool
	dst                          vniAddr
	dstOK                        bool
	port                         uint64 // unsigned long port
	vni, srcVni                  uint64 // unsigned long, ~0 for unset
	via, nhid                    uint32
	vid                          int16 // short vid, -1 for unset
	state                        uint16
	flags                        uint8
	stateMask                    uint16
	flagsMask                    uint8
	notify, inactive, norefresh  bool
}

// modify is fdb_modify's attributes from the parsed words (fdb.c:593-614).
func (a *fdbArgs) modify(mac [6]byte) *xtcpnl.BrFdbModify {
	m := &xtcpnl.BrFdbModify{State: a.state, Flags: a.flags, LLAddr: mac, NhID: a.nhid, Via: a.via}
	if a.dstOK {
		m.Dst, m.HasDst = a.dst.data, true
	}
	if a.vid >= 0 {
		m.Vlan, m.HasVlan = cint.ShortBits(a.vid), true
	}
	m.Port, _ = cint.U16From64(a.port & 0xffff) // htons((unsigned short)port)
	if a.vni != ^uint64(0) {
		m.VNI, m.HasVNI = cint.Low32(a.vni), true
	}
	if a.srcVni != ^uint64(0) {
		m.SrcVNI, m.HasSrcVNI = cint.Low32(a.srcVni), true
	}
	return m
}

// fdbModifyWord is one turn of fdb_modify's loop: it returns the index of
// the last word it consumed.
func (r *runner) fdbModifyWord(a *fdbArgs, args []string, i int) (int, error) {
	w := args[i]
	if next, done, err := r.fdbValueWord(a, args, i, "\"id\" value is invalid\n"); done {
		return next, err
	}
	switch {
	case w == wordDev:
		i++ // NEXT_ARG
		if i >= len(args) {
			return i, r.incomplete()
		}
		a.dev, a.haveDev = args[i], true
	case w == "via":
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
		idx, err := r.nameToIndex(args[i])
		if err != nil {
			return i, err
		}
		if idx == 0 { // exit(nodev(*argv)): ends a -force batch (B122)
			r.errf("Cannot find device \"%s\"\n", args[i])
			return i, exitCode(255)
		}
		a.via = idx
	case w == wordSelf:
		a.flags |= unix.NTF_SELF
	case matches(w, wordMaster):
		a.flags |= unix.NTF_MASTER
	case matches(w, "router"):
		a.flags |= unix.NTF_ROUTER
	case matches(w, "local"), matches(w, wordPermanent):
		a.state |= unix.NUD_PERMANENT
	case matches(w, "temp"), matches(w, wordStatic):
		a.state |= unix.NUD_REACHABLE
	case matches(w, "dynamic"):
		a.state |= unix.NUD_REACHABLE
		a.state &^= unix.NUD_NOARP
	case matches(w, wordVlanFdb):
		if a.vid >= 0 { // before NEXT_ARG, and a negative vid reads as unset (B114)
			return i, r.duparg2("vlan", w)
		}
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
		a.vid = cint.IntToShort(atoi(args[i]))
	case matches(w, "use"):
		a.flags |= unix.NTF_USE
	case matches(w, "extern_learn"):
		a.flags |= unix.NTF_EXT_LEARNED
	case matches(w, "sticky"):
		a.flags |= xtcpnl.NtfSticky
	case w == "activity_notify":
		a.notify = true
	case w == "inactive":
		a.inactive = true
	case w == "norefresh":
		a.norefresh = true
	default:
		if w == fdbAddrTo {
			i++
			if i >= len(args) {
				return i, r.incomplete()
			}
		}
		if matches(args[i], helpWord) {
			return i, r.fdbUsage()
		}
		if a.haveAddr {
			return i, r.duparg2(fdbAddrTo, args[i])
		}
		a.addr, a.haveAddr = args[i], true
	}
	return i, nil
}

// fdbValueWord is the keywords fdb_modify and fdb_flush share, each with a
// value: dst, nhid, port, vni and src_vni. done is false for any other
// word. nhidMsg is the path's own invarg text (B120: "id" in fdb_modify,
// "nid" in fdb_flush).
func (r *runner) fdbValueWord(a *fdbArgs, args []string, i int, nhidMsg string) (next int, done bool, err error) {
	w := args[i]
	switch w {
	case "dst", "nhid", "port", wordVni, wordSrcVni:
	default:
		return i, false, nil
	}
	i++ // NEXT_ARG
	if i >= len(args) {
		return i, true, r.incomplete()
	}
	v := args[i]
	switch w {
	case "dst":
		if a.dstOK {
			return i, true, r.duparg2("dst", v)
		}
		addr, ok := getAddr(v, r.preferredFamily)
		if !ok {
			return i, true, r.badAddrFamily(v, r.preferredFamily)
		}
		a.dst, a.dstOK = addr, true
	case "nhid":
		n, ok := getU32(v)
		if !ok {
			return i, true, r.invarg(nhidMsg, v)
		}
		a.nhid = n
	case "port":
		p, rest, _ := strtoul(v, 0)
		switch {
		case rest != "": // trailing text: the whole word is a service name (B119)
			sp, ok := r.getServByName(v, "udp")
			if !ok {
				return i, true, r.invarg("invalid port\n", v)
			}
			p = uint64(sp)
		case p > 0xffff:
			return i, true, r.invarg("invalid port\n", v)
		}
		a.port = p
	case wordVni, wordSrcVni:
		n, rest, _ := strtoul(v, 0)
		if rest != "" || n>>24 != 0 || n == ^uint64(0) {
			if w == wordVni {
				return i, true, r.invarg("invalid VNI\n", v)
			}
			return i, true, r.invarg("invalid src VNI\n", v)
		}
		if w == wordVni {
			a.vni = n
		} else {
			a.srcVni = n
		}
	}
	return i, true, nil
}

// fdbFlush is fdb_flush.
func (r *runner) fdbFlush(args []string) error {
	a := fdbArgs{vni: ^uint64(0), srcVni: ^uint64(0), vid: -1}
	for i := 0; i < len(args); i++ {
		next, err := r.fdbFlushWord(&a, args, i)
		if err != nil {
			return err
		}
		i = next
	}
	if !a.haveDev {
		r.errf("Device is a required argument.\n")
		return retCode(-1)
	}
	idx, err := r.nameToIndex(a.dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		r.errf("Cannot find bridge device \"%s\"\n", a.dev)
		return retCode(-1)
	}
	brportIdx := int16(-1)
	if a.haveBrprt {
		bi, err := r.nameToIndex(a.brport)
		if err != nil {
			return err
		}
		brportIdx = cint.IntToShort(cint.Int(bi)) // short brport_ifidx (B115)
		if brportIdx == 0 {
			r.errf("Cannot find bridge port device \"%s\"\n", a.brport)
			return retCode(-1)
		}
	}
	if a.vid >= 4096 {
		r.errf("Invalid VLAN ID \"%d\"\n", cint.ShortBits(a.vid)) // %hu
		return retCode(-1)
	}
	if a.flags&(unix.NTF_SELF|unix.NTF_MASTER) == 0 { // assume self
		a.flags |= unix.NTF_SELF
	}
	f := &xtcpnl.BrFdbFlush{State: a.state, Flags: a.flags, Ifindex: cint.Int(idx), NhID: a.nhid,
		FlagsMask: a.flagsMask, StateMask: a.stateMask}
	if brportIdx > -1 {
		f.Brport, f.HasBrport = cint.Bits(int32(brportIdx)), true
	}
	if a.vid > -1 {
		f.Vlan, f.HasVlan = cint.ShortBits(a.vid), true
	}
	if a.srcVni != ^uint64(0) {
		f.SrcVNI, f.HasSrcVNI = cint.Low32(a.srcVni), true
	}
	if a.vni != ^uint64(0) {
		f.VNI, f.HasVNI = cint.Low32(a.vni), true
	}
	f.Port, _ = cint.U16From64(a.port & 0xffff)
	if a.dstOK {
		f.Dst, f.HasDst = a.dst.data, true
	}
	return r.deliverWrite(xtcpnl.BuildBrFdbFlushWriteRequest(f, r.nextSeq()))
}

// fdbFlushStates are fdb_flush's state words: what each ORs into, or
// clears from, ndm_state, and what it ORs into the mask (fdb.c:780-798).
// dynamic is `ndm_state &= ~NUD_NOARP | NUD_PERMANENT`, which by precedence
// clears NOARP alone (B118), so its clear set is NOARP.
var fdbFlushStates = map[string]struct{ set, clear, mask uint16 }{
	"permanent":   {set: unix.NUD_PERMANENT, mask: unix.NUD_PERMANENT},
	"nopermanent": {clear: unix.NUD_PERMANENT, mask: unix.NUD_PERMANENT},
	wordStatic:    {set: unix.NUD_NOARP, mask: unix.NUD_NOARP | unix.NUD_PERMANENT},
	"nostatic":    {clear: unix.NUD_NOARP, mask: unix.NUD_NOARP},
	"dynamic":     {clear: ^(^uint16(unix.NUD_NOARP) | unix.NUD_PERMANENT), mask: unix.NUD_NOARP | unix.NUD_PERMANENT},
	"nodynamic":   {set: unix.NUD_NOARP, mask: unix.NUD_NOARP},
}

// fdbFlushFlags are fdb_flush's flag words, each [no]word setting or
// clearing its bit and masking it (fdb.c:799-828).
var fdbFlushFlags = map[string]uint8{
	"added_by_user": unix.NTF_USE,
	"extern_learn":  unix.NTF_EXT_LEARNED,
	"sticky":        xtcpnl.NtfSticky,
	"offloaded":     unix.NTF_OFFLOADED,
	"router":        unix.NTF_ROUTER,
}

// fdbFlushWord is one turn of fdb_flush's loop: it returns the index of
// the last word it consumed.
func (r *runner) fdbFlushWord(a *fdbArgs, args []string, i int) (int, error) {
	w := args[i]
	if next, done, err := r.fdbValueWord(a, args, i, "\"nid\" value is invalid\n"); done {
		return next, err
	}
	if s, ok := fdbFlushStates[w]; ok {
		a.state = a.state&^s.clear | s.set
		a.stateMask |= s.mask
		return i, nil
	}
	if bit, ok := fdbFlushFlags[w]; ok {
		a.flags |= bit
		a.flagsMask |= bit
		return i, nil
	}
	if bit, ok := fdbFlushFlags[strings.TrimPrefix(w, "no")]; ok && strings.HasPrefix(w, "no") {
		a.flags &^= bit
		a.flagsMask |= bit
		return i, nil
	}
	switch w {
	case wordDev:
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
		a.dev, a.haveDev = args[i], true
	case wordMaster:
		a.flags |= unix.NTF_MASTER
	case wordSelf:
		a.flags |= unix.NTF_SELF
	case wordBrport:
		if a.haveBrprt {
			return i, r.duparg2(wordBrport, w)
		}
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
		a.brport, a.haveBrprt = args[i], true
	case wordVlanFdb:
		if a.vid >= 0 {
			return i, r.duparg2("vlan", w)
		}
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
		a.vid = cint.IntToShort(atoi(args[i]))
	case helpWord: // NEXT_ARG and nothing else: the next word is swallowed (B117)
		i++
		if i >= len(args) {
			return i, r.incomplete()
		}
	default:
		r.errf("bridge fdb: unknown command \"%s\"?\n", w)
		return i, r.fdbUsage()
	}
	return i, nil
}

// getServByName is getservbyname(name, proto) with nsswitch's files source
// (glibc nss_files): the first line of the services file whose official
// name or an alias is name and whose protocol is proto, its port read as
// strtoul base 10 up to the '/' and cut to 16 bits by htons. A '#' starts a
// comment. A missing or unreadable file finds nothing, as glibc does.
func (r *runner) getServByName(name, proto string) (uint16, bool) {
	path := r.services
	if path == "" {
		path = servicesPath
	}
	// NixOS's /etc/services is a symlink into the store, which os.Root
	// refuses to follow out of /etc, so the file is opened where it lives.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return 0, false
	}
	root, err := os.OpenRoot(filepath.Dir(resolved))
	if err != nil {
		return 0, false
	}
	data, rerr := root.ReadFile(filepath.Base(resolved))
	if cerr := root.Close(); rerr != nil || cerr != nil {
		return 0, false
	}
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		num, pr, ok := strings.Cut(f[1], "/")
		if !ok || pr != proto {
			continue
		}
		v, rest, digits := strtoul(num, 10)
		if !digits || rest != "" {
			continue
		}
		for _, n := range append([]string{f[0]}, f[2:]...) {
			if n == name {
				p, _ := cint.U16From64(v & 0xffff)
				return p, true
			}
		}
	}
	return 0, false
}
