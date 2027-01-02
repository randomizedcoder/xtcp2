// tools/nfsxdr/schemas.go
//
// The definitions of the programs on the wire in the capture corpus, and
// for each procedure the types of its arguments and its results.

package nfsxdr

import (
	"embed"
	"fmt"
	"sort"
)

// definitions are the RPC language files under xdr/, described in the
// README there.
//
//go:embed xdr/*.x
var definitions embed.FS

// Schemas is every program's definitions, loaded.
type Schemas struct {
	// NFS3 holds NFSv3 and the mount protocol, version 3, which RFC 1813
	// defines together.
	NFS3, NFS4, NLM, Statd, Portmap *Spec
}

// Load parses the definitions.
func Load() (*Schemas, error) {
	s := &Schemas{
		NFS3:    NewSpec("nfs3"),
		NFS4:    NewSpec("nfs4"),
		NLM:     NewSpec("nlm"),
		Statd:   NewSpec("statd"),
		Portmap: NewSpec("portmap"),
	}
	read := func(spec *Spec, files ...string) error {
		for _, f := range files {
			b, err := definitions.ReadFile("xdr/" + f)
			if err != nil {
				return fmt.Errorf("%s: %w", spec.Name, err)
			}
			if err := spec.Parse(string(b)); err != nil {
				return fmt.Errorf("%s, %s: %w", spec.Name, f, err)
			}
		}
		return nil
	}
	if err := read(s.NFS3, "nfs3.x", "mount3.x"); err != nil {
		return nil, err
	}
	if err := read(s.NFS4, "nfs4.x"); err != nil {
		return nil, err
	}
	if err := read(s.NLM, "nlm4.x"); err != nil {
		return nil, err
	}
	if err := read(s.Statd, "statd.x"); err != nil {
		return nil, err
	}
	if err := read(s.Portmap, "portmap.x"); err != nil {
		return nil, err
	}
	return s, nil
}

// Procedure is one RPC procedure: its program, version and number, its
// name in its specification, the definitions it is written in, and the
// types of its arguments and of its results.
type Procedure struct {
	Program uint32
	Version uint32
	Proc    uint32
	Name    string
	Spec    *Spec
	// Args and Results are type names in Spec, or "void".
	Args    string
	Results string
}

// Procedure is the procedure with that number, or an error saying why
// there are no definitions for it.
func (s *Schemas) Procedure(program, version, proc uint32) (*Procedure, error) {
	p := &Procedure{Program: program, Version: version, Proc: proc}
	var table []procDef
	switch {
	case program == 100003 && version == 3:
		table, p.Spec = nfs3Procs, s.NFS3
	case program == 100003 && version == 4:
		table, p.Spec = nfs4Procs, s.NFS4
	case program == 100005 && version == 3:
		table, p.Spec = mount3Procs, s.NFS3
	case program == 100021 && (version == 1 || version == 3 || version == 4):
		// the three versions differ in the size of a lock owner and of
		// a process id, not in the shape of these procedures
		table, p.Spec = nlmProcs, s.NLM
	case program == 100024 && version == 1:
		table, p.Spec = statdProcs, s.Statd
	case program == 100000 && version == 2:
		table, p.Spec = portmapProcs, s.Portmap
	case program == 0x40000000 && version == 1:
		table, p.Spec = callbackProcs, s.NFS4
	default:
		return nil, fmt.Errorf("no definitions for program %d version %d", program, version)
	}
	if proc >= uint32(len(table)) || table[proc].Name == "" {
		return nil, fmt.Errorf("no definitions for program %d version %d procedure %d", program, version, proc)
	}
	p.Name, p.Args, p.Results = table[proc].Name, table[proc].Args, table[proc].Results
	return p, nil
}

// Procs lists every procedure there are definitions for, by program and
// version.
func (s *Schemas) Procs() []Procedure {
	var out []Procedure
	for _, t := range []struct {
		prog, vers uint32
		table      []procDef
		spec       *Spec
	}{
		{100003, 3, nfs3Procs, s.NFS3},
		{100003, 4, nfs4Procs, s.NFS4},
		{100005, 3, mount3Procs, s.NFS3},
		{100021, 4, nlmProcs, s.NLM},
		{100024, 1, statdProcs, s.Statd},
		{100000, 2, portmapProcs, s.Portmap},
		{0x40000000, 1, callbackProcs, s.NFS4},
	} {
		for i, p := range t.table {
			if p.Name != "" {
				out = append(out, Procedure{Program: t.prog, Version: t.vers, Proc: uint32(i), Name: p.Name, Spec: t.spec, Args: p.Args, Results: p.Results})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Program != b.Program {
			return a.Program < b.Program
		}
		return a.Proc < b.Proc
	})
	return out
}

// procDef is a procedure's name and the types of its arguments and its
// results.
type procDef struct {
	Name    string
	Args    string
	Results string
}

// The procedure tables: RFC 1813's section 3, RFC 5662's program
// definitions, RFC 1813's section 5.2, the kernel's nlm4.x, the kernel's
// fs/lockd/mon.c, RFC 1833's section 3.1 and RFC 5662's callback program.
// An entry with no name is a procedure there are no definitions for.

var nfs3Procs = []procDef{
	{"NFSPROC3_NULL", "void", "void"},
	{"NFSPROC3_GETATTR", "GETATTR3args", "GETATTR3res"},
	{"NFSPROC3_SETATTR", "SETATTR3args", "SETATTR3res"},
	{"NFSPROC3_LOOKUP", "LOOKUP3args", "LOOKUP3res"},
	{"NFSPROC3_ACCESS", "ACCESS3args", "ACCESS3res"},
	{"NFSPROC3_READLINK", "READLINK3args", "READLINK3res"},
	{"NFSPROC3_READ", "READ3args", "READ3res"},
	{"NFSPROC3_WRITE", "WRITE3args", "WRITE3res"},
	{"NFSPROC3_CREATE", "CREATE3args", "CREATE3res"},
	{"NFSPROC3_MKDIR", "MKDIR3args", "MKDIR3res"},
	{"NFSPROC3_SYMLINK", "SYMLINK3args", "SYMLINK3res"},
	{"NFSPROC3_MKNOD", "MKNOD3args", "MKNOD3res"},
	{"NFSPROC3_REMOVE", "REMOVE3args", "REMOVE3res"},
	{"NFSPROC3_RMDIR", "RMDIR3args", "RMDIR3res"},
	{"NFSPROC3_RENAME", "RENAME3args", "RENAME3res"},
	{"NFSPROC3_LINK", "LINK3args", "LINK3res"},
	{"NFSPROC3_READDIR", "READDIR3args", "READDIR3res"},
	{"NFSPROC3_READDIRPLUS", "READDIRPLUS3args", "READDIRPLUS3res"},
	{"NFSPROC3_FSSTAT", "FSSTAT3args", "FSSTAT3res"},
	{"NFSPROC3_FSINFO", "FSINFOargs", "FSINFO3res"},
	{"NFSPROC3_PATHCONF", "PATHCONF3args", "PATHCONF3res"},
	{"NFSPROC3_COMMIT", "COMMIT3args", "COMMIT3res"},
}

var nfs4Procs = []procDef{
	{"NFSPROC4_NULL", "void", "void"},
	{"NFSPROC4_COMPOUND", "COMPOUND4args", "COMPOUND4res"},
}

var mount3Procs = []procDef{
	{"MOUNTPROC3_NULL", "void", "void"},
	{"MOUNTPROC3_MNT", "dirpath", "mountres3"},
	{"MOUNTPROC3_DUMP", "void", "mountlist"},
	{"MOUNTPROC3_UMNT", "dirpath", "void"},
	{"MOUNTPROC3_UMNTALL", "void", "void"},
	{"MOUNTPROC3_EXPORT", "void", "exports"},
}

var nlmProcs = []procDef{
	{"NLMPROC4_NULL", "void", "void"},
	{"NLMPROC4_TEST", "nlm4_testargs", "nlm4_testres"},
	{"NLMPROC4_LOCK", "nlm4_lockargs", "nlm4_res"},
	{"NLMPROC4_CANCEL", "nlm4_cancargs", "nlm4_res"},
	{"NLMPROC4_UNLOCK", "nlm4_unlockargs", "nlm4_res"},
	{"NLMPROC4_GRANTED", "nlm4_testargs", "nlm4_res"},
	{"NLMPROC4_TEST_MSG", "nlm4_testargs", "void"},
	{"NLMPROC4_LOCK_MSG", "nlm4_lockargs", "void"},
	{"NLMPROC4_CANCEL_MSG", "nlm4_cancargs", "void"},
	{"NLMPROC4_UNLOCK_MSG", "nlm4_unlockargs", "void"},
	{"NLMPROC4_GRANTED_MSG", "nlm4_testargs", "void"},
	{"NLMPROC4_TEST_RES", "nlm4_testres", "void"},
	{"NLMPROC4_LOCK_RES", "nlm4_res", "void"},
	{"NLMPROC4_CANCEL_RES", "nlm4_res", "void"},
	{"NLMPROC4_UNLOCK_RES", "nlm4_res", "void"},
	{"NLMPROC4_GRANTED_RES", "nlm4_res", "void"},
	{"NLMPROC4_SM_NOTIFY", "nlm4_notifyargs", "void"},
	{"", "", ""},
	{"", "", ""},
	{"", "", ""},
	{"NLMPROC4_SHARE", "nlm4_shareargs", "nlm4_shareres"},
	{"NLMPROC4_UNSHARE", "nlm4_shareargs", "nlm4_shareres"},
	{"NLMPROC4_NM_LOCK", "nlm4_lockargs", "nlm4_res"},
	{"NLMPROC4_FREE_ALL", "nlm4_notify", "void"},
}

// statd: the kernel sends MONITOR (2) and answers SM_NOTIFY (6); of the
// others only NULL is defined here.
var statdProcs = []procDef{
	{"NULL", "void", "void"},
	{"", "", ""},
	{"SM_MON", "mon", "sm_stat_res"},
	{"SM_UNMON", "mon_id", "sm_stat"},
	{"", "", ""},
	{"", "", ""},
	{"SM_NOTIFY", "status", "void"},
}

var portmapProcs = []procDef{
	{"PMAPPROC_NULL", "void", "void"},
	{"", "", ""},
	{"", "", ""},
	{"PMAPPROC_GETPORT", "mapping", "port"},
	{"", "", ""},
	{"", "", ""},
}

var callbackProcs = []procDef{
	{"CB_NULL", "void", "void"},
	{"CB_COMPOUND", "CB_COMPOUND4args", "CB_COMPOUND4res"},
}
