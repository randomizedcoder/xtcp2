// tools/nfsreplay/replay.go
//
// The replay server: it answers a kernel NFS client's calls from a capture,
// so that the client mounts and works with nobody but the capture behind it.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// matchLevel says how far a call had to be matched to a recorded one.
type matchLevel int

const (
	matchContent matchLevel = iota // the bytes of the file, as the capture's READ replies hold them
	matchExact                     // the whole of the arguments
	matchObject                    // the file handle, or a compound's first operation after SEQUENCE
	matchProgram                   // the procedure only
	matchNone                      // the capture has no record of the procedure
)

var levelNames = map[matchLevel]string{
	matchContent: "content", matchExact: "exact", matchObject: "object", matchProgram: "program", matchNone: "miss",
}

type procID struct{ prog, vers, proc uint32 }

// entry is one recorded call and its reply.
type entry struct {
	ordinal int
	phase   string
	args    []byte
	key0    string
	key1    string
	reply   []byte
	// grant is this record's directory delegation result, if granted.
	grant []byte
	// wrapped is the RPCSEC_GSS service the reply was protected with
	wrapped string
}

// table indexes a capture's calls for matching.
type table struct {
	byProc map[procID][]*entry // in capture order
	// content is each file the capture's READ replies hold bytes of, by
	// its handle
	content map[string]*fileContent
	// delegation is a recorded, granted directory delegation's result
	delegation []byte
	snapshot   bool
	mu         sync.Mutex
	// served is, for each procedure, the ordinal of the entry it served
	// last: a call is answered from the capture's next matching record.
	served map[procID]int
}

// newTable indexes a capture's calls. boundary is -1 for the end of the
// capture, or the ordinal of the last message of a phase, to serve the
// server's state as it stood at the end of that phase.
func newTable(c *capture, boundary int) *table {
	t := &table{byProc: map[procID][]*entry{}, content: map[string]*fileContent{}, served: map[procID]int{}}
	// A snapshot contains only exchanges completed by the boundary.
	// The call can precede the boundary while its reply follows it.
	messages := c.messages
	var completed map[*message]bool
	if boundary >= 0 {
		t.snapshot = true
		messages = messages[:boundary+1]
		// A message is indexed by its first frame. Its final fragment
		// must also precede the next phase marker.
		endFrame := c.frames + 1
		for _, marker := range c.markers {
			if marker.frame > messages[boundary].Frame {
				endFrame = marker.frame
				break
			}
		}
		completed = make(map[*message]bool)
		for _, m := range messages {
			if !m.rpc.call && m.LastFrame < endFrame {
				completed[m] = true
			}
		}
	}
	for i, m := range messages {
		if !m.rpc.call || m.reply == nil || (completed != nil && !completed[m.reply]) {
			continue
		}
		e := &entry{ordinal: i, phase: m.Phase, args: m.rpc.args, reply: m.reply.raw, wrapped: m.rpc.wrapped}
		e.key0, e.key1 = matchKeys(m.rpc.prog, m.rpc.vers, m.rpc.proc, m.rpc.args)
		if m.rpc.wrapped == wrappedPrivacy {
			// the payload is encrypted: a key that no clear request has
			e.key0, e.key1 = "\x00"+m.XID, "\x00"+m.XID
		}
		id := procID{m.rpc.prog, m.rpc.vers, m.rpc.proc}
		t.byProc[id] = append(t.byProc[id], e)
		t.addContent(m)
		if id == (procID{progNFS, 4, 1}) {
			if _, _, ok := dirDelegation(m.rpc.args); ok {
				e.grant = delegationResult(m)
				if t.delegation == nil {
					t.delegation = e.grant
				}
			}
		}
	}
	return t
}

// addContent indexes successful READ replies by file handle.
func (t *table) addContent(m *message) {
	if m.rpc.prog != progNFS || m.rpc.wrapped != "" || m.reply == nil || m.reply.rpc.replyStat != 0 || m.reply.rpc.acceptStat != 0 || m.reply.rpc.resultsLen < 0 {
		return
	}
	if m.rpc.vers == 3 && m.rpc.proc == procRead3 {
		handle, r, ok := read3Args(m.rpc.args)
		result, valid := read3Result(m.reply.raw[m.reply.rpc.resultsOff:])
		if ok && valid {
			f := t.file(handle)
			f.add(r.off, result.data, result.eof)
			f.attrs = result.attrs
		}
		return
	}
	if m.rpc.vers != 4 || m.rpc.proc != 1 {
		return
	}
	handle, reads, ok := pureReadCompound(m.rpc.args)
	if !ok || handle == nil {
		return
	}
	data, ok := readResults(m.reply.raw, m.reply.rpc.resultsOff, len(reads))
	if !ok {
		return
	}
	f := t.file(handle)
	for i, r := range reads {
		f.add(r.off, data[i].data, data[i].eof)
	}
}

func (t *table) file(handle []byte) *fileContent {
	f := t.content[string(handle)]
	if f == nil {
		f = &fileContent{}
		t.content[string(handle)] = f
	}
	return f
}

// matches says whether an entry matches a request at a level: the whole of
// the arguments, the object it is about, or (for matchProgram) any entry.
func (e *entry) matches(level matchLevel, key0, key1 string) bool {
	switch level {
	case matchExact:
		return e.key0 == key0
	case matchObject:
		return e.key1 == key1
	case matchProgram:
		return true
	case matchContent, matchNone:
		// the file's bytes answer content, and nothing answers none: no
		// entry matches at either level
		return false
	}
	return false
}

// nextMatching returns the first entry after the one of ordinal AFTER that
// matches at a level; when no later entry does, the first one that matches,
// as the capture starts over.
func nextMatching(list []*entry, level matchLevel, key0, key1 string, after int) *entry {
	var first *entry
	for _, e := range list {
		if !e.matches(level, key0, key1) {
			continue
		}
		if e.ordinal > after {
			return e
		}
		if first == nil {
			first = e
		}
	}
	return first
}

// answer finds the recorded reply for a call. A call is answered from the
// capture's next record of it: the first matching one after the record last
// served to its procedure, or, when no later one matches, the first in the
// capture, as the capture starts over. A record matches by the whole of the
// arguments, else by the object it is about, else as any record of the
// procedure. A READ without an exact match needs the requested byte range.
func (t *table) answer(req rpcMsg) ([]byte, matchLevel) {
	level, from, _ := t.answerFrom(req)
	if from == nil {
		return unavailableReply(req.xid), level
	}
	return servedReply(from, req), level
}

// servedReply prepares a recorded reply for a request: under the RPCSEC_GSS
// integrity service, its framing comes off for a client that called without
// the service, and then it takes the request's xid and SEQUENCE sequence
// number.
func servedReply(from *entry, req rpcMsg) []byte {
	reply := from.reply
	if from.wrapped == wrappedIntegrity && req.wrapped == "" {
		if plain, ok := clearReply(reply, from.wrapped); ok {
			reply = plain
		}
	}
	if req.prog != progNFS || req.vers != 4 || req.proc != 1 {
		return adaptReply(reply, req.xid, nil)
	}
	return adaptReply(reply, req.xid, req.args)
}

// answerFrom is answer before the reply is prepared for the request, naming
// the entry it came from and the keys the request was matched by, for the
// server's log.
func (t *table) answerFrom(req rpcMsg) (matchLevel, *entry, string) {
	key0, key1 := matchKeys(req.prog, req.vers, req.proc, req.args)
	id := procID{req.prog, req.vers, req.proc}
	list := t.byProc[id]
	t.mu.Lock()
	defer t.mu.Unlock()
	served, ok := t.served[id]
	if !ok {
		served = -1 // nothing served to the procedure yet
	}
	limit := matchNone
	if t.snapshot {
		// A handle first seen later cannot borrow an unrelated file's reply.
		limit = matchProgram
	}
	if selective(req.prog, req.vers, req.proc, req.args) {
		// a name or a directory page selects the object the reply is about:
		// no other request's record is about it (the limit is the first
		// level not tried)
		limit = matchObject
	}
	switch id {
	case procID{progNFS, 3, procRead3}:
		limit = matchObject
	case procID{progNFS, 4, 1}:
		if _, _, pure := pureReadCompound(req.args); pure {
			limit = matchObject
		}
	}
	for level := matchExact; level < limit; level++ {
		if e := nextMatching(list, level, key0, key1, served); e != nil {
			t.served[id] = e.ordinal
			return level, e, key1
		}
	}
	return matchNone, nil, key1
}

// selector types, by the protocols' own definitions (tools/nfsxdr/xdr):
// a name picks an object out of a directory, a cookie a page of one.
var selectorTypes = map[string]bool{
	"filename3":   true, // NFSv3: LOOKUP, CREATE, MKDIR, SYMLINK, MKNOD, REMOVE, RMDIR, RENAME, LINK
	"cookie3":     true, // NFSv3: READDIR, READDIRPLUS
	"component4":  true, // NFSv4: LOOKUP, CREATE, MKDIR, SYMLINK, MKNOD, REMOVE, RENAME, LINK, OPEN's file, SEC_LABEL
	"nfs_cookie4": true, // NFSv4: READDIR, READDIRPLUS
}

// schemas are the wire definitions the selector rule is read by, loaded
// once.
var schemas = sync.OnceValue(func() *nfsxdr.Schemas {
	s, err := nfsxdr.Load()
	if err != nil {
		return nil
	}
	return s
})

// selective says whether the arguments of a call select an object beyond
// their file handle: a name in a directory, or a page of a directory. Such
// a call is answered from a record of itself alone -- a lookup of one name
// answered with another's has the client find an inode whose file id is
// not the one its handle names (fs/nfs/inode.c: "fileid changed"). The
// rule rests on a selector the definitions find; arguments they cannot
// read are matched as they were.
func selective(prog, vers, proc uint32, args []byte) bool {
	s := schemas()
	if s == nil {
		return false
	}
	tree := nfsmutate.Walk(s, nfsmutate.Target{Program: prog, Version: vers, Proc: proc, Bytes: args})
	if tree == nil {
		return false
	}
	for _, f := range nfsmutate.Flatten(tree) {
		if selectorTypes[f.Type] {
			return true
		}
	}
	return false
}

// maxMisses is how many calls answered from another request's record the
// stats describe.
const maxMisses = 64

// stats counts the replies served, by how they were matched.
type stats struct {
	mu     sync.Mutex
	levels map[string]int
	byProc map[procID]map[matchLevel]int
	// misses describe the first calls answered from another request's
	// record, when serving verbosely
	misses []string
}

func newStats() *stats {
	return &stats{levels: map[string]int{}, byProc: map[procID]map[matchLevel]int{}}
}

// miss notes a call answered from another request's record.
func (s *stats) miss(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.misses) < maxMisses {
		s.misses = append(s.misses, line)
	}
}

func (s *stats) count(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.levels[name]++
}

func (s *stats) add(id procID, level matchLevel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := levelNames[level]
	s.levels[name]++
	if s.byProc[id] == nil {
		s.byProc[id] = map[matchLevel]int{}
	}
	s.byProc[id][level]++
}

// write prints the counts, the totals first and then each procedure.
func (s *stats) write(w io.Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.levels))
	for name := range s.levels {
		names = append(names, name)
	}
	sort.Strings(names)
	total := 0
	for _, name := range names {
		fmt.Fprintf(w, "%s=%d\n", name, s.levels[name])
		if strings.HasPrefix(name, "content") || strings.HasPrefix(name, "exact") || strings.HasPrefix(name, "object") || strings.HasPrefix(name, "program") || name == "miss" {
			total += s.levels[name]
		}
	}
	fmt.Fprintf(w, "calls=%d\n", total)
	for _, line := range s.misses {
		fmt.Fprintf(w, "miss %s\n", line)
	}
	ids := make([]procID, 0, len(s.byProc))
	for id := range s.byProc {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		if a.prog != b.prog {
			return a.prog < b.prog
		}
		if a.vers != b.vers {
			return a.vers < b.vers
		}
		return a.proc < b.proc
	})
	for _, id := range ids {
		parts := make([]string, 0, 4)
		for level := matchContent; level <= matchNone; level++ {
			if n := s.byProc[id][level]; n > 0 {
				parts = append(parts, levelNames[level]+"="+strconv.Itoa(n))
			}
		}
		fmt.Fprintf(w, "program=%d version=%d proc=%d %s\n", id.prog, id.vers, id.proc, strings.Join(parts, " "))
	}
}

// server answers calls from a table on the ports the capture's server used.
type server struct {
	table *table
	stats *stats
	logf  func(format string, args ...any)
	// verbose logs every answer that came from another request
	verbose bool
	// mutator changes replies before the client reads them; nil when no
	// reply is changed
	mutator *mutator
	// trace writes each call and the reply it got, for triage; nil for none
	trace *trace
}

// readAnswer assembles a READ from the file's recorded bytes when the
// client chooses a different offset or count.
func (s *server) readAnswer(req rpcMsg) ([]byte, bool) {
	if req.prog == progNFS && req.vers == 3 && req.proc == procRead3 && req.wrapped == "" {
		return s.table.read3Answer(req)
	}
	if req.prog != progNFS || req.vers != 4 || req.proc != 1 || req.wrapped != "" {
		return nil, false
	}
	handle, reads, pure := pureReadCompound(req.args)
	if !pure || handle == nil {
		return nil, false
	}
	_, seqArgs, _, _ := compoundLayout(req.args)
	file := s.table.content[string(handle)]
	if file == nil {
		return nil, false
	}
	for _, r := range reads {
		if _, _, ok := file.read(r.off, int(r.count)); !ok {
			s.logf("xid %08x: a read of %d bytes at %d of a file the capture holds %d bytes of", req.xid, r.count, r.off, file.size)
			s.stats.miss(fmt.Sprintf("xid=%08x read=%d@%d file=%x held=%d", req.xid, r.count, r.off, handle, file.size))
			return nil, false
		}
	}
	return readReply(req, seqArgs, true, reads, file), true
}

// handleAt is the file handle PUTFH's arguments hold at POS, when they hold
// one.
func handleAt(args []byte, pos int) ([]byte, bool) {
	if pos+8 > len(args) {
		return nil, false
	}
	n := int(be32(args[pos+4 : pos+8]))
	if n == 0 || n > 1024 || pos+8+pad4(n) > len(args) {
		return nil, false
	}
	return args[pos+8 : pos+8+n], true
}

// readReply is a successful RPC reply to REQ, a compound of READS of FILE:
// SEQUENCE's result echoing the call, a successful PUTFH's when PUT says the
// compound has one, and each read's data.
func readReply(req rpcMsg, seqArgs int, put bool, reads []readArg, file *fileContent) []byte {
	out := make([]byte, 24)
	put32(out[0:4], req.xid)
	put32(out[4:8], 1) // a reply; accepted, with the null verifier
	// COMPOUND4res: the status, the call's tag, the number of results
	out = append(out, 0, 0, 0, 0)
	tagEnd := 4 + pad4(int(be32(req.args[0:4])))
	if tagEnd > len(req.args) {
		return nil
	}
	out = append(out, req.args[:tagEnd]...)
	n := 1 + len(reads)
	if put {
		n++
	}
	out = append(out, u32(uint32(n))...)
	// SEQUENCE4res: the status, the session id, the call's sequence number,
	// its slot and highest slot, that again as the target highest slot, and
	// no status flags
	out = append(out, u32(opSequence)...)
	out = append(out, u32(0)...)
	out = append(out, req.args[seqArgs:seqArgs+28]...)
	out = append(out, req.args[seqArgs+24:seqArgs+28]...)
	out = append(out, u32(0)...)
	if put {
		// PUTFH4res: the status alone
		out = append(out, u32(opPutfh)...)
		out = append(out, u32(0)...)
	}
	for _, r := range reads {
		data, eof, _ := file.read(r.off, int(r.count))
		out = append(out, u32(opRead)...)
		out = append(out, u32(0)...)
		out = append(out, u32(bool32(eof))...)
		out = append(out, u32(uint32(len(data)))...)
		out = append(out, data...)
		if pad := pad4(len(data)) - len(data); pad > 0 {
			out = append(out, make([]byte, pad)...)
		}
	}
	return out
}

// bool32 is an XDR boolean.
func bool32(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// serverPorts lists the ports the capture's server answered on, by transport.
func serverPorts(c *capture) map[string]map[uint16]bool {
	ports := map[string]map[uint16]bool{"tcp": {}, "udp": {}}
	for _, s := range c.streams {
		transport := "tcp"
		if s.udp {
			transport = "udp"
		}
		ports[transport][s.responder.port] = true
	}
	return ports
}

// listen binds every port the capture's server used and serves on them until
// the process ends.
func (s *server) listen(c *capture) error {
	for transport, set := range serverPorts(c) {
		for port := range set {
			addr := fmt.Sprintf(":%d", port)
			if transport == "tcp" {
				ln, err := new(net.ListenConfig).Listen(context.Background(), "tcp", addr)
				if err != nil {
					return err
				}
				go func() {
					for {
						conn, err := ln.Accept()
						if err != nil {
							return
						}
						go s.serveTCP(conn)
					}
				}()
				continue
			}
			pc, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", addr)
			if err != nil {
				return err
			}
			go s.serveUDP(pc)
		}
	}
	return nil
}

// serveTCP reads RPC records from a connection and answers each call on it.
// A reply from the client, which is its answer to a callback, is dropped.
func (s *server) serveTCP(conn net.Conn) {
	defer func() {
		if err := conn.Close(); err != nil {
			s.logf("%s: close: %v", conn.RemoteAddr(), err)
		}
	}()
	r := bufio.NewReader(conn)
	for {
		var body []byte
		for {
			var header [4]byte
			if _, err := io.ReadFull(r, header[:]); err != nil {
				return
			}
			n := int(be32(header[:]) & 0x7fffffff)
			if n > 1<<26 {
				s.logf("%s: record of %d bytes", conn.RemoteAddr(), n)
				return
			}
			fragment := make([]byte, n)
			if _, err := io.ReadFull(r, fragment); err != nil {
				return
			}
			body = append(body, fragment...)
			if be32(header[:])&0x80000000 != 0 {
				break
			}
		}
		s.handle(body, func(reply []byte) error {
			out := make([]byte, 4+len(reply))
			put32(out[:4], uint32(len(reply))|0x80000000)
			copy(out[4:], reply)
			_, err := conn.Write(out)
			return err
		})
	}
}

// serveUDP answers each datagram from its sender's address.
func (s *server) serveUDP(pc net.PacketConn) {
	buf := make([]byte, 65536)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		raw := append([]byte(nil), buf[:n]...)
		s.handle(raw, func(reply []byte) error {
			_, err := pc.WriteTo(reply, addr)
			return err
		})
	}
}

// registration says whether a call is a client's service registering itself
// with the portmapper, or the portmapper's NULL procedure. A client's lock
// manager and statd register over the well-known port, which the replay
// server binds; a capture holds the portmapper's lookups of the server's
// services, which are answered from the capture as any other call is. A
// registration is not looked up in the capture, and is accepted as a
// portmapper accepts one: it has no effect on what the lookups answer.
func registration(req rpcMsg) bool {
	return req.prog == progPortmap && req.proc <= 2
}

// registrationReply is the portmapper's answer to a registration, TRUE, and
// to its NULL procedure, which has no results.
func registrationReply(xid, proc uint32) []byte {
	out := make([]byte, 24)
	put32(out[0:4], xid)
	put32(out[4:8], 1)  // a reply
	put32(out[8:12], 0) // accepted
	if proc != 0 {
		out = append(out, 0, 0, 0, 1) // TRUE
	}
	return out
}

// clearReply serves a reply recorded under the RPCSEC_GSS integrity service
// to a client that called without it: an accepted reply whose payload is in
// the clear behind a length and the sequence number, with a checksum after
// it. The null verifier replaces the RPCSEC_GSS one, and the payload is
// served alone. A reply that was not accepted is left as it was recorded.
// The service comes from the record: a sealed body has a length of its own,
// and cannot be told from an integrity one by its shape.
func clearReply(reply []byte, wrapped string) ([]byte, bool) {
	if wrapped != wrappedIntegrity {
		return nil, false
	}
	if len(reply) < 24 || be32(reply[4:8]) != 1 || be32(reply[8:12]) != 0 || be32(reply[12:16]) != rpcGSS {
		return nil, false
	}
	off := 20 + pad4(int(be32(reply[16:20])))
	if len(reply) < off+12 || be32(reply[off:off+4]) != 0 {
		return nil, false
	}
	n := int(be32(reply[off+4 : off+8]))
	if n < 4 || off+4+n > len(reply) {
		return nil, false
	}
	out := make([]byte, 24, 20+n)
	put32(out[0:4], be32(reply[0:4]))
	put32(out[4:8], 1) // a reply; accepted, with the null verifier
	return append(out, reply[off+12:off+8+n]...), true
}

// handle answers one RPC message.
func (s *server) handle(raw []byte, send func([]byte) error) {
	req, err := parseRPC(raw)
	if err != nil {
		s.stats.count("unparsed")
		s.logf("%v", err)
		return
	}
	if !req.call {
		s.stats.count("client_replies")
		return
	}
	if registration(req) {
		// counted apart from the answers the capture gives
		s.stats.count("registrations")
		if err := send(registrationReply(req.xid, req.proc)); err != nil {
			s.logf("xid %08x: %v", req.xid, err)
		}
		return
	}
	level, from, key1 := s.table.answerFrom(req)
	var reply []byte
	if from == nil {
		if data, ok := s.readAnswer(req); ok {
			reply, level = data, matchContent
		}
	} else {
		reply = servedReply(from, req)
		if req.prog == progNFS && req.vers == 4 && req.proc == 1 {
			_, _, want := dirDelegation(req.args)
			if want && from.grant == nil {
				reply = adaptDelegation(reply, s.table.delegation, true)
			} else if !want && from.grant != nil {
				reply = adaptDelegation(reply, from.grant, false)
			}
			if reply == nil {
				level = matchNone
			} else if want {
				s.stats.count("delegation")
			}
		}
	}
	if level == matchNone {
		reply = unavailableReply(req.xid)
	}
	s.stats.add(procID{req.prog, req.vers, req.proc}, level)
	switch {
	case level == matchNone:
		s.logf("xid %08x: no record of program %d version %d proc %d", req.xid, req.prog, req.vers, req.proc)
	case s.verbose && level == matchContent:
		s.logf("xid %08x: program %d proc %d answered from the files", req.xid, req.prog, req.proc)
	case s.verbose && level != matchExact:
		s.logf("xid %08x: program %d proc %d answered from another request (%s): asked for %x, record %d of phase %s, asked for %x",
			req.xid, req.prog, req.proc, levelNames[level], key1, from.ordinal, from.phase, from.key1)
		s.stats.miss(fmt.Sprintf("xid=%08x prog=%d vers=%d proc=%d record=%d phase=%q asked=%x had=%x", req.xid, req.prog, req.vers, req.proc, from.ordinal, from.phase, req.args[:min(1024, len(req.args))], from.args[:min(1024, len(from.args))]))
	case s.verbose:
		s.logf("xid %08x: program %d proc %d answered from record %d of phase %s", req.xid, req.prog, req.proc, from.ordinal, from.phase)
	}
	if s.trace != nil {
		s.trace.write(req, reply, level)
	}
	if err := send(s.mutator.apply(req, reply)); err != nil {
		s.logf("xid %08x: %v", req.xid, err)
	}
}

// boundaryOf finds the ordinal of the last message of a phase, which is the
// state to serve when the replay is asked for that phase. NAME is a marker's
// text, optionally followed by #n for its n-th occurrence; without it, the
// last one.
func boundaryOf(c *capture, name string) (int, error) {
	want, nth := name, -1
	if i := strings.LastIndex(name, "#"); i >= 0 {
		n, err := strconv.Atoi(name[i+1:])
		if err != nil || n < 1 {
			return 0, fmt.Errorf("snapshot %q: #%s is not a positive number", name, name[i+1:])
		}
		want, nth = name[:i], n
	}
	boundary := -1
	occurrences := 0
	for i, m := range c.messages {
		if m.Phase != want {
			continue
		}
		if i == 0 || c.messages[i-1].Phase != want {
			occurrences++
		}
		if nth < 0 || occurrences == nth {
			boundary = i
		}
	}
	if boundary < 0 {
		return 0, fmt.Errorf("snapshot %q is not a phase of this capture; its phases are %s", want, strings.Join(uniq(phasesOf(c)), ", "))
	}
	return boundary, nil
}

// phasesOf lists a capture's phases in order of first message.
func phasesOf(c *capture) []string {
	names := make([]string, 0, len(c.markers))
	for _, m := range c.messages {
		names = append(names, m.Phase)
	}
	return names
}

func uniq(names []string) []string {
	out := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// trace is the server's record of each call and the reply it got (-trace):
// the arguments in full, and the reply's length and first words.
type trace struct {
	mu  sync.Mutex
	w   io.Writer
	err error
}

// traceHead is how much of each reply the trace holds: the RPC header, the
// results' status and what follows, short of a reply's data.
const traceHead = 136

func newTrace(w io.Writer) *trace { return &trace{w: w} }

// write records one call.
func (t *trace) write(req rpcMsg, reply []byte, level matchLevel) {
	t.mu.Lock()
	defer t.mu.Unlock()
	head := reply
	if len(head) > traceHead {
		head = head[:traceHead]
	}
	_, t.err = fmt.Fprintf(t.w, "xid=%08x prog=%d vers=%d proc=%d level=%s args=%x reply=%d bytes, head=%x\n",
		req.xid, req.prog, req.vers, req.proc, levelNames[level], req.args, len(reply), head)
}

// err reports the first write that failed.
func (t *trace) failed() error { return t.err }
