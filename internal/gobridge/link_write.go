//go:build gobridge_write

package gobridge

import (
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// bridge/link.c brlink_modify (332-639) at iproute2 v7.2.0: `bridge link
// set`, one RTM_SETLINK for PF_BRIDGE. The values are kept as the C keeps
// them, so the narrowing is the C's (upstream/iproute2-bridge-write.md):
// mcast_router is atoi into __s8 (B77), cost atoi into __u32 and sent only
// when > 0 (B78), priority atoi into __s16 (B79), state strtol into __s8
// with no range (B80), mcast_max_groups get_s32 and sent only when >= 0
// (B83). hwmode assigns the flags where self and master OR them (B81),
// PROTINFO is sent even when empty (B82), an on/off failure returns -EINVAL
// (rc 234, B84), an unknown word is usage (B85), and dev is checked only
// after the loop (B90), with its own device text (B89).

// BRIDGE_FLAGS_* and BRIDGE_MODE_* (include/uapi/linux/if_bridge.h).
const (
	bridgeFlagsMaster = 1
	bridgeFlagsSelf   = 2
	bridgeModeVeb     = 0
	bridgeModeVepa    = 1
)

// rcEINVAL is `return -EINVAL` from a command: parse_on_off's failure,
// which main returns as 234.
const rcEINVAL = retCode(-int(unix.EINVAL))

// linkArgs is brlink_modify's locals: the PROTINFO's on/off words set in
// place, and the values kept as the C keeps them until the send decides.
type linkArgs struct {
	dev         string
	haveDev     bool
	p           xtcpnl.BrPortProtinfo
	mcastRouter int8 // __s8, -1 unset
	maxGroups   int32
	cost        uint32
	priority    int16
	state       int8
	mode        xtcpnl.BrU16 // __s16 mode = -1: Set is mode >= 0
	flags       uint16
	backupPort  xtcpnl.BrU32 // int backup_port_idx = -1: Set is != -1
	backupNhid  xtcpnl.BrU32
}

// linkValueWords are brlink_modify's keywords that take a value (NEXT_ARG),
// besides the on/off words.
var linkValueWords = map[string]bool{
	wordDev: true, wordMcastRouter: true, wordMcastMaxGroups: true, "cost": true, "priority": true,
	wordState: true, "hwmode": true, "backup_port": true, "backup_nhid": true,
}

// linkWrite is brlink_modify; args follow `set` (or `change`).
func (r *runner) linkWrite(args []string) error {
	a := linkArgs{mcastRouter: -1, maxGroups: -1, priority: -1, state: -1}
	p := &a.p
	onOff := map[string]*xtcpnl.BrU8{
		"guard": &p.Guard, "hairpin": &p.Mode, "fastleave": &p.FastLeave, "root_block": &p.Protect,
		wordLearning: &p.Learning, "learning_sync": &p.LearningSync, "flood": &p.UnicastFlood,
		"mcast_flood": &p.McastFlood, "bcast_flood": &p.BcastFlood, "mcast_to_unicast": &p.McastToUcast,
		wordNeighSuppress: &p.NeighSuppress, "neigh_vlan_suppress": &p.NeighVlanSupp,
		wordNeighForwardGrat: &p.NeighFwdGrat, "vlan_tunnel": &p.VlanTunnel, "isolated": &p.Isolated,
		wordLocked: &p.Locked, "mab": &p.Mab,
	}
	for i := 0; i < len(args); i++ {
		w := args[i]
		dst, isOnOff := onOff[w]
		var v string
		if isOnOff || linkValueWords[w] {
			i++ // NEXT_ARG
			if i >= len(args) {
				return r.incomplete()
			}
			v = args[i]
		}
		if isOnOff {
			on, err := r.parseOnOff(w, v)
			if err != nil {
				return err
			}
			*dst = xtcpnl.BrU8{Set: true, V: on}
			continue
		}
		if err := r.linkWord(&a, w, v); err != nil {
			return err
		}
	}
	if !a.haveDev {
		r.errf("Device is a required argument.\n") // B90
		return retCode(-1)
	}
	idx, err := r.nameToIndex(a.dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		r.errf("Cannot find bridge device \"%s\"\n", a.dev) // B89
		return retCode(-1)
	}

	// The sends' tests, link.c:546-614: the sentinels, and cost's > 0.
	p.McastRouter = xtcpnl.BrU8{Set: a.mcastRouter >= 0, V: cint.SCharBits(a.mcastRouter)}
	p.McastMaxGroups = xtcpnl.BrU32{Set: a.maxGroups >= 0, V: cint.Bits(a.maxGroups)}
	p.Cost = xtcpnl.BrU32{Set: a.cost > 0, V: a.cost}
	p.Priority = xtcpnl.BrU16{Set: a.priority >= 0, V: cint.ShortBits(a.priority)}
	p.State = xtcpnl.BrU8{Set: a.state >= 0, V: cint.SCharBits(a.state)}
	p.BackupPort = a.backupPort
	p.BackupNhid = a.backupNhid
	// ifi_index is an int assigned ll_name_to_index's unsigned.
	w := xtcpnl.BrLinkWrite{Ifindex: cint.Int(idx), Protinfo: p, AfSpec: xtcpnl.BrAfSpecFlags{Flags: a.flags, Mode: a.mode}}
	return r.deliverWrite(xtcpnl.BuildBrLinkWriteRequest(&w, r.nextSeq()))
}

// linkWord is one non-on/off arm of brlink_modify's loop; v is its value
// when it takes one.
func (r *runner) linkWord(a *linkArgs, w, v string) error {
	switch w {
	case wordDev:
		a.dev, a.haveDev = v, true
	case wordMcastRouter:
		a.mcastRouter = cint.IntToSChar(atoi(v)) // B77
	case wordMcastMaxGroups:
		g, ok := getS32(v)
		if !ok {
			return r.invarg("invalid mcast_max_groups", v)
		}
		a.maxGroups = g
	case "cost":
		a.cost = cint.Bits(atoi(v)) // B78
	case "priority":
		a.priority = cint.IntToShort(atoi(v)) // B79
	case wordState:
		n, end, _ := strtol(v, 10)
		a.state = cint.LongToSChar(n) // B80
		if v == "" || end != len(v) {
			s := parseStpState(v)
			if s < 0 {
				r.errf("Error: invalid STP port state\n")
				return retCode(-1)
			}
			a.state = s
		}
	case "hwmode":
		a.flags = bridgeFlagsSelf // assigned, not ORed: B81
		switch v {
		case "vepa":
			a.mode = xtcpnl.BrU16{Set: true, V: bridgeModeVepa}
		case "veb":
			a.mode = xtcpnl.BrU16{Set: true, V: bridgeModeVeb}
		default:
			r.errf("Mode argument must be \"vepa\" or \"veb\".\n")
			return retCode(-1)
		}
	case wordSelf:
		a.flags |= bridgeFlagsSelf
	case wordMaster:
		a.flags |= bridgeFlagsMaster
	case "backup_port":
		idx, err := r.nameToIndex(v)
		if err != nil {
			return err
		}
		if idx == 0 {
			r.errf("Error: device %s does not exist\n", v)
			return retCode(-1)
		}
		a.backupPort = xtcpnl.BrU32{Set: true, V: idx}
	case "nobackup_port":
		a.backupPort = xtcpnl.BrU32{Set: true}
	case "backup_nhid":
		n, ok := getU32(v)
		if !ok {
			return r.invarg("invalid backup_nhid", v)
		}
		a.backupNhid = xtcpnl.BrU32{Set: true, V: n}
	default:
		return r.linkUsage() // B85
	}
	return nil
}

// parseOnOff is lib/utils.c parse_on_off: "off" 0, "on" 1 (strcmp), or
// the error and -EINVAL, which brlink_modify returns (B84).
func (r *runner) parseOnOff(msg, v string) (uint8, error) {
	switch v {
	case "off":
		return 0, nil
	case "on":
		return 1, nil
	}
	r.errf("Error: argument of \"%s\" must be one of \"off\", \"on\", not \"%s\"\n", msg, v)
	return 0, rcEINVAL
}

// parseStpState is bridge/link.c parse_stp_state: the BR_STATE_* index of
// an exact state name, or -1.
func parseStpState(s string) int8 {
	for i, n := range xtcpnl.BridgePortStates {
		if n == s {
			return cint.LongToSChar(int64(i)) // 0-4
		}
	}
	return -1
}

// strtol is C strtol(s, &end, base) on a 64-bit long: leading space, a
// sign, base 0's 0x, 0b and 0 prefixes, the digits; end is the index past what
// was read (0 when no digit was), and a value past LONG_MAX or LONG_MIN
// saturates with over set (ERANGE).
func strtol(s string, base uint64) (v int64, end int, over bool) {
	mag, neg, end, over := strtoMag(s, base)
	if neg {
		n, ok := cint.NegInt64(mag)
		if over || !ok {
			return math.MinInt64, end, true
		}
		return n, end, false
	}
	n, ok := cint.Int64(mag)
	if over || !ok {
		return math.MaxInt64, end, true
	}
	return n, end, false
}

// strtoMag reads strtol's and strtoul's magnitude and sign. over is the
// magnitude past 2^64-1.
func strtoMag(s string, base uint64) (mag uint64, neg bool, end int, over bool) {
	i := len(s) - len(strings.TrimLeft(s, " \t\n\v\f\r"))
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	hexPrefix := i+2 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X')
	if hexPrefix {
		_, hexPrefix = digitValue(s[i+2], 16)
	}
	// glibc 2.38's C23 strtol and strtoul also read 0b with base 0 or 2,
	// when a binary digit follows, and iproute2's _GNU_SOURCE selects them:
	// bridge 7.2.0 takes mcast_router 0b10 as 2.
	binPrefix := i+2 < len(s) && s[i] == '0' && (s[i+1] == 'b' || s[i+1] == 'B') && (s[i+2] == '0' || s[i+2] == '1')
	switch {
	case (base == 0 || base == 16) && hexPrefix:
		base = 16
		i += 2
	case (base == 0 || base == 2) && binPrefix:
		base = 2
		i += 2
	case base == 0 && i < len(s) && s[i] == '0':
		base = 8
	case base == 0:
		base = 10
	}
	start := i
	for ; i < len(s); i++ {
		d, ok := digitValue(s[i], base)
		if !ok {
			break
		}
		if mag > (math.MaxUint64-d)/base {
			over = true
		}
		mag = mag*base + d
	}
	if i == start {
		return 0, false, 0, false
	}
	return mag, neg, i, over
}

// digitValue is c's value as a digit of base (at most 16), and whether it
// is one.
func digitValue(c byte, base uint64) (uint64, bool) {
	var d uint64
	switch {
	case c >= '0' && c <= '9':
		d = uint64(c - '0')
	case c >= 'a' && c <= 'f':
		d = uint64(c-'a') + 10
	case c >= 'A' && c <= 'F':
		d = uint64(c-'A') + 10
	default:
		return 0, false
	}
	return d, d < base
}

// getS32 is lib/utils.c get_s32(&v, s, 0): the whole string, in range.
func getS32(s string) (int32, bool) {
	if s == "" {
		return 0, false
	}
	v, end, over := strtol(s, 0)
	if end == 0 || end != len(s) || over || v > math.MaxInt32 || v < math.MinInt32 {
		return 0, false
	}
	return cint.LongToInt(v), true
}

// getU32 is lib/utils.c get_u32(&v, s, 0): strtoul, the whole string, at
// most 0xffffffff.
func getU32(s string) (uint32, bool) {
	n, ok := getUnsigned(s, math.MaxUint32)
	if !ok {
		return 0, false
	}
	return cint.U32From64(n)
}

// getUnsigned is lib/utils.c get_u8, get_u16, get_u32 and get_u64 with base
// 0 (319-410): strtoul (strtoull), the whole string, overflow refused, and
// the result at most max. strtoul negates a "-" magnitude, so "-1" is
// 2^64-1, past every max but get_u64's, and "-18446744073709551615" is 1
// (B105). get_u64's overflow test reads a stale errno; no capture can say
// what it holds, so only a real overflow is refused here.
func getUnsigned(s string, maxV uint64) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	mag, neg, end, over := strtoMag(s, 0)
	if end == 0 || end != len(s) || over {
		return 0, false
	}
	if neg {
		mag = -mag
	}
	return mag, mag <= maxV
}
