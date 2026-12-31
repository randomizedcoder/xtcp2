package render

import "strings"

// This file is `ip -o`: _SL_ is "\\" and not a newline (ip/ip.c:301). Only
// the breaks ip writes through _SL_ or print_nl change; a literal "\n" stays.

// onelineSL is _SL_ under -o.
const onelineSL = `\`

// aliasNLCst stands for a newline inside a kernel string, which ip prints
// as it is. A C string cannot hold a NUL, so no text has one already.
const aliasNLCst = "\x00"

// Oneline is one message whose last newline is a literal and whose others
// are _SL_, which is print_linkinfo, print_route and most others.
func Oneline(text string) string {
	body, ended := strings.CutSuffix(text, "\n")
	body = OnelineAll(body)
	if ended {
		body += "\n"
	}
	return body
}

// OnelineAll is a message that ends in print_nl too, so the next one starts
// on the same line.
func OnelineAll(text string) string {
	return strings.ReplaceAll(text, "\n", onelineSL)
}

// OnelineText is the link stanza under -o. An alias or altname may hold a
// newline of its own, which ip does not change.
func (v LinkView) OnelineText() string {
	v.IfAlias = strings.ReplaceAll(v.IfAlias, "\n", aliasNLCst)
	alt := make([]string, len(v.AltNames))
	for i, n := range v.AltNames {
		alt[i] = strings.ReplaceAll(n, "\n", aliasNLCst)
	}
	v.AltNames = alt
	return strings.ReplaceAll(Oneline(v.Text()), aliasNLCst, "\n")
}

// OnelineText is `ip -o -0 address show`: the link line and, under -s, a
// counter block that ends in print_nl. The other families print no link.
func (g AddrGroupView) OnelineText() string {
	if g.Headerless {
		return ""
	}
	text := g.LinkView.OnelineText()
	if g.LinkStats != nil {
		text += OnelineAll(linkStatsText(g.units, *g.LinkStats, g.linkStatsExtended, g.linkStatsCarrier) + "\n")
	}
	return text
}

// MacsecOneline is a SecY under -o. ipmacsec.c breaks lines with print_nl in
// two places only: before the cipher suite and after the offload type.
func MacsecOneline(text string) string {
	text = strings.Replace(text, "\n"+macsecPrefixCst+"cipher suite: ", onelineSL+macsecPrefixCst+"cipher suite: ", 1)
	if i := strings.LastIndex(text, "\n"+macsecPrefixCst+"offload: "); i >= 0 {
		text = text[:i+1] + OnelineAll(text[i+1:])
	}
	return text
}

// L2tpTunnelOneline is print_tunnel under -o: every break is print_nl but
// the one after the UDP checksum.
func L2tpTunnelOneline(text string) string {
	if strings.Contains(text, "\n  UDP checksum: ") {
		return Oneline(text)
	}
	return OnelineAll(text)
}

// L2tpSessionOneline is print_session under -o, where the offsets' line ends
// in a literal newline.
func L2tpSessionOneline(text string) string {
	head, tail, ok := strings.Cut(text, l2tpOffsetsCst)
	if !ok {
		return Oneline(text)
	}
	return OnelineAll(head) + l2tpOffsetsCst + Oneline(tail)
}
