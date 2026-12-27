package goip

import (
	"encoding/json"
	"io"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/internal/jsonw"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// This file is what -br and -o change. ip reads `brief` in four printers,
// print_linkinfo, print_addrinfo, print_selected_addrinfo and print_neigh,
// and every other object ignores it.

// writeLine writes one message that ends in a literal newline.
func (c *runCtx) writeLine(text string) error {
	if c.oneline {
		text = render.Oneline(text)
	}
	_, err := io.WriteString(c.out, text)
	return err
}

// writeOpen writes one message that ends in print_nl: under -o nothing ends
// its line, and the next message follows on it.
func (c *runCtx) writeOpen(text string) error {
	if c.oneline {
		text = render.OnelineAll(text)
	}
	_, err := io.WriteString(c.out, text)
	return err
}

// writeXfrm writes one xfrm message, whose printers break every line with
// _SL_ and add a newline of their own under -o.
func (c *runCtx) writeXfrm(text string) error {
	if c.oneline {
		text = render.OnelineAll(text) + "\n"
	}
	_, err := io.WriteString(c.out, text)
	return err
}

// printsFlushed reports whether a flush prints what it copies: its printers
// return after the copy unless show_stats is above one.
func (c *runCtx) printsFlushed() bool { return c.showStats > 1 }

// asText runs write with -j off: a flush opens no JSON, so prints text.
func (c *runCtx) asText(write func() error) error {
	was := c.json
	c.json = false
	defer func() { c.json = was }()
	return write()
}

// texter is a pointer to a view that prints as one message.
type texter[V any] interface {
	*V
	Text() string
}

// writeViews writes views as a JSON array under -j, else as writeTexts does.
func writeViews[V any, P texter[V]](c *runCtx, views []V) error {
	if c.json {
		return c.writeJSON(views)
	}
	return writeTexts[V, P](c, views)
}

// writeTexts writes each view as a message of its own.
func writeTexts[V any, P texter[V]](c *runCtx, views []V) error {
	for i := range views {
		if err := c.writeLine(P(&views[i]).Text()); err != nil {
			return err
		}
	}
	return nil
}

// writeJSON writes v as ip's json_writer does under this invocation's -p,
// or for Show as encoding/json does.
func (c *runCtx) writeJSON(v any) error {
	if c.plainJSON {
		return json.NewEncoder(c.out).Encode(v)
	}
	doc, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeDoc(doc)
}

// writeDoc writes the JSON document doc, and jsonw_destroy's newline.
func (c *runCtx) writeDoc(doc []byte) error {
	if c.plainJSON {
		_, err := c.out.Write(append(doc, '\n'))
		return err
	}
	_, err := c.out.Write(append(jsonw.Format(doc, c.pretty), '\n'))
	return err
}

// writeArrayOpen writes the array a failed dump leaves open.
func (c *runCtx) writeArrayOpen() error {
	l := jsonw.Layout{Pretty: c.pretty}
	_, err := c.out.Write(l.StartArray(nil))
	return err
}

// newPrinter is a render.Printer under this invocation's -j , -p and -o.
func (c *runCtx) newPrinter() *render.Printer {
	p := render.NewPrinter(c.json)
	p.SetOneline(c.oneline)
	p.SetPretty(c.pretty)
	p.SetUnits(c.units)
	return p
}

// addrOneline reports filter.oneline's no_link: -o without -br, for any
// family but -0's, prints addresses and no link.
func (c *runCtx) addrOneline(family uint8) bool {
	return c.oneline && !c.brief && family != unix.AF_PACKET
}

// renderAddrBrief is ipaddr_list_flush_or_save's print loop under -br. A
// link print_linkinfo refuses prints nothing, and one `label` is given for
// prints its addresses with no name, as print_linkinfo returns before it.
func renderAddrBrief(c *runCtx, svc *service.Service, f *addrFilter, links []xtcpnl.LinkInfo, addrs []xtcpnl.AddrInfo) error {
	packet := f.family == unix.AF_PACKET
	var objects []any
	if c.json {
		objects = make([]any, 0, len(links))
	}
	for i := range links {
		mode := f.linkMode(&links[i])
		if mode == addrLinkSkip || (packet && mode == addrLinkHeaderless) {
			if c.json {
				objects = append(objects, struct{}{})
			}
			continue
		}
		var v render.LinkBriefView
		if mode == addrLinkPrint {
			resolveLinkTarget(c, svc, links[i])
			v = render.LinkBriefViewOf(links[i], c.lltab)
		}
		if packet {
			pv := v.WithPacket(links[i], c.lltab)
			if c.json {
				objects = append(objects, pv)
			} else if _, err := io.WriteString(c.out, pv.Text()); err != nil {
				return err
			}
			continue
		}
		g := render.AddrBriefView{LinkBriefView: v, Headerless: mode == addrLinkHeaderless}
		own := linkAddrs(c, f, &links[i], addrs)
		for j := range own {
			g.AddrInfo = append(g.AddrInfo, render.AddrBriefEntryOf(own[j]))
		}
		if c.json {
			objects = append(objects, g)
		} else if _, err := io.WriteString(c.out, g.Text()); err != nil {
			return err
		}
	}
	if c.json {
		return c.writeJSON(objects)
	}
	return nil
}

// renderAddrOneline is the same loop under -o: print_linkinfo does not run,
// so its own tests, `label`, `master`, `type` and `group`, do not either, and
// each address leads with its index and device. `up` and `down` still hold,
// as print_selected_addrinfo tests them again.
func renderAddrOneline(c *runCtx, f *addrFilter, links []xtcpnl.LinkInfo, addrs []xtcpnl.AddrInfo) error {
	groups := make([]render.AddrGroupView, 0, len(links))
	for i := range links {
		g := render.AddrGroupView{Headerless: true, AddrInfo: []render.AddrView{}}
		up := links[i].Flags&unix.IFF_UP != 0
		if (!f.up || up) && (!f.down || !up) {
			dev := c.lltab.IndexToName(links[i].Index)
			own := linkAddrs(c, f, &links[i], addrs)
			for j := range own {
				g.AddrInfo = append(g.AddrInfo, own[j].WithDevice(links[i].Index, dev))
			}
		}
		groups = append(groups, g)
	}
	if c.json {
		return c.writeJSON(groups)
	}
	for i := range groups {
		for j := range groups[i].AddrInfo {
			if _, err := io.WriteString(c.out, groups[i].AddrInfo[j].OnelineText()); err != nil {
				return err
			}
		}
	}
	return nil
}

// linkAddrs is print_selected_addrinfo's loop over one link: each address
// that passes, and under -j a `{}` for one print_addrinfo drops, as 7.3.0
// opens the object before the filter (87cb3f41 fixes it).
func linkAddrs(c *runCtx, f *addrFilter, li *xtcpnl.LinkInfo, addrs []xtcpnl.AddrInfo) []render.AddrView {
	views := []render.AddrView{}
	for j := range addrs {
		switch {
		case f.matchAddr(&addrs[j], li, c.lltab.IndexToName):
			views = append(views, render.AddrViewOf(addrs[j], c.numeric))
		case c.json && f.opensAddrObject(&addrs[j], li):
			views = append(views, render.AddrView{Filtered: true})
		}
	}
	return views
}
