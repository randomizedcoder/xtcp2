// tools/nfsreplay/capture.go
//
// The index of one capture: every RPC message, where its bytes are, and
// which step of the workload it belongs to; and the manifest of the corpus.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// message is one RPC message of a capture and where to find it. The byte
// range is the injection point: a proxy that counts RPC messages on a
// connection sees this one as the len-th on its stream, in its direction.
type message struct {
	Transport string `json:"transport"` // "tcp" or "udp"
	Stream    int    `json:"stream"`    // the connection or conversation, numbered in order of first packet
	// dir and type are independent of each other: on an NFSv4.1
	// connection the server also calls back to the client (CB_COMPOUND,
	// program 0x40000000) in the s2c direction.
	Dir string `json:"dir"` // "c2s" from the client, "s2c" from the server
	// TCP: offset is where the RPC message begins in the direction's bytes,
	// after its 4-byte record header (which is at offset - 4, and holds the
	// message's length with the top bit set); length is of the message alone.
	// UDP: offset is 0.
	Offset    int    `json:"offset"`
	Length    int    `json:"length"`
	Frame     int    `json:"frame"`      // carries the first byte
	LastFrame int    `json:"last_frame"` // carries the last byte
	XID       string `json:"xid"`
	Type      string `json:"type"` // "call" or "reply"
	// calls: the procedure, in an object of its own so that NULL is not
	// omitted as a zero.
	Call *callInfo `json:"call,omitempty"`
	// replies: the RPC-level state, and for the programs whose results begin
	// with one, the status.
	State  string `json:"state,omitempty"`
	Status *int32 `json:"status,omitempty"`
	// Wrapped names the RPCSEC_GSS protection of the payload, integrity or
	// privacy, for the messages under it; with integrity, the arguments and
	// the results are still readable.
	Wrapped string `json:"wrapped,omitempty"`
	// Phase names the last marker sent before the message's first byte.
	Phase string `json:"phase"`

	// not written: the parsed header, the bytes, and the pairing: the reply
	// to a call, the call a reply answers.
	rpc   rpcMsg
	raw   []byte
	reply *message
	call  *message
}

// callInfo names a call's procedure.
type callInfo struct {
	Program uint32 `json:"program"`
	Version uint32 `json:"version"`
	Proc    uint32 `json:"proc"`
}

// acceptStates names the accept states of a reply.
var acceptStates = []string{"ok", "prog_unavail", "prog_mismatch", "proc_unavail", "garbage_args", "system_err"}

type capture struct {
	name     string
	linkType uint32
	frames   int
	streams  []*stream
	messages []*message
	markers  []marker
	// other counts the streams that are not RPC: the capture holds every
	// loopback packet, and the Kerberos exchanges between rpc.gssd and the
	// KDC are among them.
	other int
	path  string
}

// isRPC says whether a stream's first message is an RPC message.
func (s *stream) isRPC() bool {
	var first []byte
	if s.udp {
		for _, d := range []*direction{s.c2s, s.s2c} {
			if d != nil && len(d.datagrams) > 0 {
				first = d.datagrams[0].payload
				break
			}
		}
	} else {
		for _, d := range []*direction{s.c2s, s.s2c} {
			if d == nil || len(d.data) == 0 {
				continue
			}
			// the first record alone: a later one may be malformed, which is
			// the index's error to report
			end, ok := firstRecordEnd(d.data)
			if !ok {
				return false
			}
			first = recordBody(d.data, end)
			break
		}
	}
	_, err := parseRPC(first)
	return err == nil
}

// indexCapture finds the RPC messages of a capture and the phase of each.
func indexCapture(name string, packets []packet, linkType uint32) (*capture, error) {
	streams, markers, err := buildStreams(packets, linkType)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	c := &capture{name: name, linkType: linkType, frames: len(packets), streams: streams, markers: markers}
	for _, s := range streams {
		if !s.isRPC() {
			c.other++
			continue
		}
		for dirName, d := range map[string]*direction{"c2s": s.c2s, "s2c": s.s2c} {
			if d == nil {
				continue
			}
			if s.udp {
				for _, dg := range d.datagrams {
					if err := c.add(s, dirName, dg.payload, recordRange{from: 0, to: len(dg.payload)}, dg.frame, dg.frame); err != nil {
						return nil, err
					}
				}
				continue
			}
			records, err := rpcRecords(d.data)
			if err != nil {
				return nil, fmt.Errorf("%s, stream %d, %s: %w", name, s.id, dirName, err)
			}
			for _, r := range records {
				if err := c.add(s, dirName, d.data[r.from:r.to], r, d.frameAt(r.from), d.frameAt(r.to-1)); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := c.pairAndPhase(); err != nil {
		return nil, err
	}
	return c, nil
}

// add parses one message. A frame whose bytes are not an RPC message is an
// error: everything on the capture's connections is RPC.
func (c *capture) add(s *stream, dirName string, raw []byte, r recordRange, frame, lastFrame int) error {
	rpc, err := parseRPC(raw)
	if err != nil {
		return fmt.Errorf("%s, frame %d: %w", c.name, frame, err)
	}
	typ := "reply"
	if rpc.call {
		typ = "call"
	}
	transport := "tcp"
	if s.udp {
		transport = "udp"
	}
	m := &message{
		Transport: transport, Stream: s.id, Dir: dirName,
		Offset: r.from, Length: r.to - r.from,
		Frame: frame, LastFrame: lastFrame,
		XID: fmt.Sprintf("%08x", rpc.xid), Type: typ,
		rpc: rpc, raw: raw,
		Wrapped: rpc.wrapped,
	}
	if rpc.call {
		m.Call = &callInfo{Program: rpc.prog, Version: rpc.vers, Proc: rpc.proc}
	}
	if !rpc.call {
		m.State = "denied"
		if rpc.replyStat == 0 {
			m.State = acceptStates[rpc.acceptStat]
		}
	}
	c.messages = append(c.messages, m)
	return nil
}

// msgKey identifies a message by its stream and xid.
type msgKey struct {
	stream int
	xid    uint32
}

// pairAndPhase orders the messages, pairs each reply with its call, and
// names the phase of each.
func (c *capture) pairAndPhase() error {
	sort.SliceStable(c.messages, func(i, j int) bool {
		a, b := c.messages[i], c.messages[j]
		if a.Frame != b.Frame {
			return a.Frame < b.Frame
		}
		if a.Type != b.Type {
			return a.Type == "call"
		}
		return a.Stream < b.Stream
	})
	calls := map[msgKey]*message{}
	for _, m := range c.messages {
		if m.rpc.call {
			calls[msgKey{m.Stream, m.rpc.xid}] = m
			continue
		}
		call := calls[msgKey{m.Stream, m.rpc.xid}]
		if call == nil {
			return fmt.Errorf("%s: frame %d is a reply to no call on stream %d", c.name, m.Frame, m.Stream)
		}
		call.reply = m
		m.call = call
		// the protection of the reply is the call's
		m.rpc.wrapped = call.rpc.wrapped
		m.Wrapped = m.rpc.wrapped
		if m.State == "ok" {
			wrapResults(&m.rpc, m.raw, call.rpc.wrapped)
		}
		if m.State == "ok" && m.rpc.resultsLen >= 0 && statusFirst(call.rpc.prog, call.rpc.proc) && len(m.raw) >= m.rpc.resultsOff+4 {
			status := int32(be32(m.raw[m.rpc.resultsOff:]))
			m.Status = &status
		}
	}
	markers := append([]marker(nil), c.markers...)
	sort.SliceStable(markers, func(i, j int) bool { return markers[i].frame < markers[j].frame })
	// The messages are in frame order, so each marker, when reached, names
	// the phase of every message after it until the next marker.
	current := ""
	next := 0
	for _, m := range c.messages {
		for next < len(markers) && markers[next].frame <= m.Frame {
			current = markers[next].text
			next++
		}
		m.Phase = current
	}
	return nil
}

// mount is how the client mounted the server in a capture, as nfsstat -m
// reports it.
type mount struct {
	Server  string `json:"server"`
	Path    string `json:"path"`
	Options string `json:"options"`
}

// readMountInfo reads the first two lines of `nfsstat -m` output for one
// mount: the server and path, and the options the replay needs from its
// flags. A mount with no sec flag used AUTH_SYS.
func readMountInfo(r io.Reader) (mount, error) {
	var m mount
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	var flags string
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, " from "); i >= 0 && m.Server == "" {
			serverPath := strings.TrimSpace(line[i+len(" from "):])
			if j := strings.LastIndex(serverPath, ":"); j >= 0 {
				m.Server, m.Path = serverPath[:j], serverPath[j+1:]
			}
		}
		if i := strings.Index(line, "Flags:"); i >= 0 {
			flags = line[i+len("Flags:"):]
			break
		}
	}
	if m.Server == "" || flags == "" {
		return m, fmt.Errorf("not an nfsstat -m entry")
	}
	sec := "sys"
	opts := map[string]string{}
	for _, f := range strings.FieldsFunc(flags, func(r rune) bool { return r == ',' || r == '\t' || r == ' ' }) {
		k, v, found := strings.Cut(f, "=")
		if found || k == "nordirplus" {
			opts[k] = v
		}
	}
	if v, found := opts["sec"]; found {
		sec = v
	}
	m.Options = "vers=" + opts["vers"] + ",proto=" + opts["proto"] + ",sec=" + sec
	if _, ok := opts["nordirplus"]; ok {
		m.Options += ",nordirplus"
	}
	return m, sc.Err()
}

type programStat struct {
	Version uint32         `json:"version"`
	Calls   int            `json:"calls"`
	Procs   map[string]int `json:"procs"`
}

type manifestCapture struct {
	Name     string `json:"name"`
	File     string `json:"file"`
	SHA256   string `json:"sha256"`
	Bytes    int    `json:"bytes"`
	Frames   int    `json:"frames"`
	LinkType uint32 `json:"link_type"`
	Mount    mount  `json:"mount"`
	Messages string `json:"messages"`
	Calls    int    `json:"calls"`
	Replies  int    `json:"replies"`
	// OtherStreams are not RPC and not indexed: Kerberos, on the captures
	// that use RPCSEC_GSS.
	OtherStreams int                    `json:"other_streams"`
	Programs     map[string]programStat `json:"programs"`
	Phases       []string               `json:"phases"`
}

type manifest struct {
	Schema       int               `json:"schema"`
	Kernel       string            `json:"kernel"`
	SourceCommit string            `json:"source_commit"`
	MarkerPort   int               `json:"marker_port"`
	Captures     []manifestCapture `json:"captures"`
}

// loadCapture reads a pcap and indexes it; path is kept for the tests, which
// read the packets again.
func loadCapture(path, name string) (*capture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	linkType, packets, err := readPcap(f)
	if err != nil {
		return nil, err
	}
	c, err := indexCapture(name, packets, linkType)
	if err != nil {
		return nil, err
	}
	c.path = path
	return c, nil
}

// writeIndex writes a capture's messages, one JSON object per line.
func writeIndex(w io.Writer, c *capture) error {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	for _, m := range c.messages {
		if err := enc.Encode(m); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// describe summarizes a capture for the manifest.
func describe(c *capture) (manifestCapture, error) {
	d := manifestCapture{Name: c.name, Frames: c.frames, LinkType: c.linkType, Messages: "index/" + c.name + ".jsonl", Programs: map[string]programStat{}, OtherStreams: c.other}
	for _, m := range c.messages {
		if m.rpc.call {
			d.Calls++
			k := fmt.Sprintf("%d", m.rpc.prog)
			p := d.Programs[k]
			p.Version = m.rpc.vers
			p.Calls++
			if p.Procs == nil {
				p.Procs = map[string]int{}
			}
			p.Procs[fmt.Sprintf("%d", m.rpc.proc)]++
			d.Programs[k] = p
		} else {
			d.Replies++
		}
	}
	seen := map[string]bool{}
	for _, mk := range c.markers {
		if !seen[mk.text] {
			seen[mk.text] = true
			d.Phases = append(d.Phases, mk.text)
		}
	}
	return d, nil
}

// buildManifest indexes every capture of a corpus directory and returns the
// manifest with each capture's file facts filled in.
func buildManifest(dir, kernel, commit string) (*manifest, []*capture, error) {
	files, err := filepath.Glob(filepath.Join(dir, "captures", "*.pcap"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	m := &manifest{Schema: 1, Kernel: kernel, SourceCommit: commit, MarkerPort: markerPort}
	var captures []*capture
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".pcap")
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		sum := sha256.Sum256(data)
		c, err := loadCapture(file, name)
		if err != nil {
			return nil, nil, err
		}
		mountFile, err := os.Open(filepath.Join(dir, "mounts", name+".txt"))
		if err != nil {
			return nil, nil, err
		}
		mi, err := readMountInfo(mountFile)
		if closeErr := mountFile.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		d, err := describe(c)
		if err != nil {
			return nil, nil, err
		}
		d.File = "captures/" + filepath.Base(file)
		d.SHA256 = hex.EncodeToString(sum[:])
		d.Bytes = len(data)
		d.Mount = mi
		m.Captures = append(m.Captures, d)
		captures = append(captures, c)
	}
	return m, captures, nil
}
