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

// linkWrite is brlink_modify; args follow `set` (or `change`).
func (r *runner) linkWrite(args []string) error {
	var (
		dev         string
		haveDev     bool
		p           xtcpnl.BrPortProtinfo
		mcastRouter int8  = -1
		maxGroups   int32 = -1
		cost        uint32
		priority    int16        = -1
		state       int8         = -1
		mode        xtcpnl.BrU16 // __s16 mode = -1: Set is mode >= 0
		flags       uint16
		backupPort  xtcpnl.BrU32 // int backup_port_idx = -1: Set is != -1
		backupNhid  xtcpnl.BrU32
	)
	onOff := map[string]*xtcpnl.BrU8{
		"guard": &p.Guard, "hairpin": &p.Mode, "fastleave": &p.FastLeave, "root_block": &p.Protect,
		"learning": &p.Learning, "learning_sync": &p.LearningSync, "flood": &p.UnicastFlood,
		"mcast_flood": &p.McastFlood, "bcast_flood": &p.BcastFlood, "mcast_to_unicast": &p.McastToUcast,
		"neigh_suppress": &p.NeighSuppress, "neigh_vlan_suppress": &p.NeighVlanSupp,
		"neigh_forward_grat": &p.NeighFwdGrat, "vlan_tunnel": &p.VlanTunnel, "isolated": &p.Isolated,
		"locked": &p.Locked, "mab": &p.Mab,
	}
	for i := 0; i < len(args); i++ {
		w := args[i]
		// NEXT_ARG: the word's value, or incomplete_command's exit.
		next := func() (string, error) {
			i++
			if i >= len(args) {
				return "", r.incomplete()
			}
			return args[i], nil
		}
		if dst, ok := onOff[w]; ok {
			v, err := next()
			if err != nil {
				return err
			}
			on, err := r.parseOnOff(w, v)
			if err != nil {
				return err
			}
			*dst = xtcpnl.BrU8{Set: true, V: on}
			continue
		}
		var v string
		switch w {
		case wordDev, "mcast_router", "mcast_max_groups", "cost", "priority", "state", "hwmode",
			"backup_port", "backup_nhid":
			var err error
			if v, err = next(); err != nil {
				return err
			}
		}
		switch w {
		case wordDev:
			dev, haveDev = v, true
		case "mcast_router":
			mcastRouter = cint.IntToSChar(atoi(v)) // B77
		case "mcast_max_groups":
			g, ok := getS32(v)
			if !ok {
				return r.invarg("invalid mcast_max_groups", v)
			}
			maxGroups = g
		case "cost":
			cost = cint.Bits(atoi(v)) // B78
		case "priority":
			priority = cint.IntToShort(atoi(v)) // B79
		case "state":
			n, end, _ := strtol(v, 10)
			state = cint.LongToSChar(n) // B80
			if v == "" || end != len(v) {
				s := parseStpState(v)
				if s < 0 {
					r.errf("Error: invalid STP port state\n")
					return retCode(-1)
				}
				state = s
			}
		case "hwmode":
			flags = bridgeFlagsSelf // assigned, not ORed: B81
			switch v {
			case "vepa":
				mode = xtcpnl.BrU16{Set: true, V: bridgeModeVepa}
			case "veb":
				mode = xtcpnl.BrU16{Set: true, V: bridgeModeVeb}
			default:
				r.errf("Mode argument must be \"vepa\" or \"veb\".\n")
				return retCode(-1)
			}
		case "self":
			flags |= bridgeFlagsSelf
		case "master":
			flags |= bridgeFlagsMaster
		case "backup_port":
			idx, err := r.nameToIndex(v)
			if err != nil {
				return err
			}
			if idx == 0 {
				r.errf("Error: device %s does not exist\n", v)
				return retCode(-1)
			}
			backupPort = xtcpnl.BrU32{Set: true, V: idx}
		case "nobackup_port":
			backupPort = xtcpnl.BrU32{Set: true}
		case "backup_nhid":
			n, ok := getU32(v)
			if !ok {
				return r.invarg("invalid backup_nhid", v)
			}
			backupNhid = xtcpnl.BrU32{Set: true, V: n}
		default:
			return r.linkUsage() // B85
		}
	}
	if !haveDev {
		r.errf("Device is a required argument.\n") // B90
		return retCode(-1)
	}
	idx, err := r.nameToIndex(dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		r.errf("Cannot find bridge device \"%s\"\n", dev) // B89
		return retCode(-1)
	}

	// The sends' tests, link.c:546-614: the sentinels, and cost's > 0.
	p.McastRouter = xtcpnl.BrU8{Set: mcastRouter >= 0, V: cint.SCharBits(mcastRouter)}
	p.McastMaxGroups = xtcpnl.BrU32{Set: maxGroups >= 0, V: cint.Bits(maxGroups)}
	p.Cost = xtcpnl.BrU32{Set: cost > 0, V: cost}
	p.Priority = xtcpnl.BrU16{Set: priority >= 0, V: cint.ShortBits(priority)}
	p.State = xtcpnl.BrU8{Set: state >= 0, V: cint.SCharBits(state)}
	p.BackupPort = backupPort
	p.BackupNhid = backupNhid
	// ifi_index is an int assigned ll_name_to_index's unsigned.
	w := xtcpnl.BrLinkWrite{Ifindex: cint.Int(idx), Protinfo: &p, AfSpec: xtcpnl.BrAfSpecFlags{Flags: flags, Mode: mode}}
	return r.deliverWrite(xtcpnl.BuildBrLinkWriteRequest(&w, r.nextSeq()))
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
// sign, base 0's 0x and 0 prefixes, the digits; end is the index past what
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
	switch {
	case (base == 0 || base == 16) && hexPrefix:
		base = 16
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
// most 0xffffffff. strtoul negates a "-" magnitude, so only "-0" passes.
func getU32(s string) (uint32, bool) {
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
	return cint.U32From64(mag)
}
