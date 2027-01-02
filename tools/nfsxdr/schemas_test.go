package nfsxdr

import (
	"strings"
	"testing"
)

// TestProcedures checks the procedure tables against the numbers the
// protocols publish, and that each procedure's types are defined.
func TestProcedures(t *testing.T) {
	schemas, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		description string
		program     uint32
		version     uint32
		proc        uint32
		name        string // the procedure's name; empty when there is none
		args        string
		results     string
		expected    string // text of the error, when there are no definitions
	}{
		{description: "NFSv3's first procedure after NULL", program: 100003, version: 3, proc: 1, name: "NFSPROC3_GETATTR", args: "GETATTR3args", results: "GETATTR3res"},
		{description: "NFSv3's FSINFO, which RFC 1813 names without the version digit", program: 100003, version: 3, proc: 19, name: "NFSPROC3_FSINFO", args: "FSINFOargs", results: "FSINFO3res"},
		{description: "NFSv3's last procedure", program: 100003, version: 3, proc: 21, name: "NFSPROC3_COMMIT", args: "COMMIT3args", results: "COMMIT3res"},
		{description: "NFSv4's NULL", program: 100003, version: 4, proc: 0, name: "NFSPROC4_NULL", args: "void", results: "void"},
		{description: "NFSv4's one other procedure", program: 100003, version: 4, proc: 1, name: "NFSPROC4_COMPOUND", args: "COMPOUND4args", results: "COMPOUND4res"},
		{description: "the mount protocol's MNT", program: 100005, version: 3, proc: 1, name: "MOUNTPROC3_MNT", args: "dirpath", results: "mountres3"},
		{description: "the mount protocol's last procedure", program: 100005, version: 3, proc: 5, name: "MOUNTPROC3_EXPORT", args: "void", results: "exports"},
		{description: "NLM v4's LOCK", program: 100021, version: 4, proc: 2, name: "NLMPROC4_LOCK", args: "nlm4_lockargs", results: "nlm4_res"},
		{description: "NLM v1 shares v4's definitions", program: 100021, version: 1, proc: 2, name: "NLMPROC4_LOCK", args: "nlm4_lockargs", results: "nlm4_res"},
		{description: "NLM v3 shares v4's definitions", program: 100021, version: 3, proc: 4, name: "NLMPROC4_UNLOCK", args: "nlm4_unlockargs", results: "nlm4_res"},
		{description: "NLM's SHARE, after the undefined procedures", program: 100021, version: 4, proc: 20, name: "NLMPROC4_SHARE", args: "nlm4_shareargs", results: "nlm4_shareres"},
		{description: "statd's SM_MON", program: 100024, version: 1, proc: 2, name: "SM_MON", args: "mon", results: "sm_stat_res"},
		{description: "statd's SM_NOTIFY", program: 100024, version: 1, proc: 6, name: "SM_NOTIFY", args: "status", results: "void"},
		{description: "portmap's GETPORT", program: 100000, version: 2, proc: 3, name: "PMAPPROC_GETPORT", args: "mapping", results: "port"},
		{description: "the callback program's COMPOUND", program: 0x40000000, version: 1, proc: 1, name: "CB_COMPOUND", args: "CB_COMPOUND4args", results: "CB_COMPOUND4res"},
		{description: "NFSv2, which the corpus does not hold", program: 100003, version: 2, proc: 1, expected: "no definitions for program 100003 version 2"},
		{description: "NFSv4's procedure 2, which does not exist", program: 100003, version: 4, proc: 2, expected: "no definitions for program 100003 version 4 procedure 2"},
		{description: "NLM's first undefined procedure", program: 100021, version: 4, proc: 17, expected: "no definitions for program 100021 version 4 procedure 17"},
		{description: "portmap's undefined procedure 1", program: 100000, version: 2, proc: 1, expected: "no definitions for program 100000 version 2 procedure 1"},
		{description: "statd's undefined procedure 4", program: 100024, version: 1, proc: 4, expected: "no definitions for program 100024 version 1 procedure 4"},
		{description: "a version of mountd there are no definitions for", program: 100005, version: 1, proc: 1, expected: "no definitions for program 100005 version 1"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			p, err := schemas.Procedure(tt.program, tt.version, tt.proc)
			if tt.expected != "" {
				if err == nil {
					t.Fatalf("found %s, expected an error holding %q", p.Name, tt.expected)
				}
				if !strings.Contains(err.Error(), tt.expected) {
					t.Fatalf("error %q, expected it to hold %q", err, tt.expected)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Name != tt.name || p.Args != tt.args || p.Results != tt.results {
				t.Fatalf("procedure %d of program %d version %d is %s(%s) (%s), expected %s(%s) (%s)",
					tt.proc, tt.program, tt.version, p.Name, p.Args, p.Results, tt.name, tt.args, tt.results)
			}
		})
	}
}

// TestProcedureTypes checks that every procedure's arguments and
// results are types its definitions hold.
func TestProcedureTypes(t *testing.T) {
	schemas, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// NFSv3's 22, NFSv4's 2, the mount protocol's 6, NLM's 21, statd's
	// 4, portmap's 2, the callback program's 2
	procs := schemas.Procs()
	if len(procs) != 59 {
		t.Fatalf("%d procedures, expected 59", len(procs))
	}
	for _, p := range procs {
		for _, name := range []string{p.Args, p.Results} {
			if name == "" {
				t.Errorf("procedure %d of program %d version %d (%s) has a type missing", p.Proc, p.Program, p.Version, p.Name)
				continue
			}
			if _, err := p.Spec.Lookup(name); err != nil {
				t.Errorf("procedure %s: %v", p.Name, err)
			}
		}
	}
}

// TestConstants checks the definitions' constants against numbers known
// independently of them: from the RFCs' tables, and from the kernel's
// own protocol headers.
func TestConstants(t *testing.T) {
	schemas, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		description string
		spec        *Spec
		name        string
		// enumName is set for a member of an enum, which is not a
		// constant of the namespace.
		enumName string
		expected int64
	}{
		{description: "NFSv4.1's PUTFH opcode, which every compound carries", spec: schemas.NFS4, name: "OP_PUTFH", enumName: "nfs_opnum4", expected: 22},
		{description: "NFSv4.1's READ opcode", spec: schemas.NFS4, name: "OP_READ", enumName: "nfs_opnum4", expected: 25},
		{description: "NFSv4.1's EXCHANGE_ID opcode", spec: schemas.NFS4, name: "OP_EXCHANGE_ID", enumName: "nfs_opnum4", expected: 42},
		{description: "NFSv4.1's CREATE_SESSION opcode", spec: schemas.NFS4, name: "OP_CREATE_SESSION", enumName: "nfs_opnum4", expected: 43},
		{description: "NFSv4.1's GET_DIR_DELEGATION opcode", spec: schemas.NFS4, name: "OP_GET_DIR_DELEGATION", enumName: "nfs_opnum4", expected: 46},
		{description: "NFSv4.1's SEQUENCE opcode", spec: schemas.NFS4, name: "OP_SEQUENCE", enumName: "nfs_opnum4", expected: 53},
		{description: "NFSv4.1's ILLEGAL opcode", spec: schemas.NFS4, name: "OP_ILLEGAL", enumName: "nfs_opnum4", expected: 10044},
		{description: "an NFSv4 verifier's size", spec: schemas.NFS4, name: "NFS4_VERIFIER_SIZE", expected: 8},
		{description: "an NFSv4 session identifier's size", spec: schemas.NFS4, name: "NFS4_SESSIONID_SIZE", expected: 16},
		{description: "an NFSv4 file handle's size", spec: schemas.NFS4, name: "NFS4_FHSIZE", expected: 128},
		{description: "NFSv3's file handle size", spec: schemas.NFS3, name: "NFS3_FHSIZE", expected: 64},
		{description: "NFSv3's cookie verifier size", spec: schemas.NFS3, name: "NFS3_COOKIEVERFSIZE", expected: 8},
		{description: "NFSv3's write verifier size", spec: schemas.NFS3, name: "NFS3_WRITEVERFSIZE", expected: 8},
		{description: "NFSv3's stale handle error", spec: schemas.NFS3, name: "NFS3ERR_STALE", enumName: "nfsstat3", expected: 70},
		{description: "NFSv3's bad handle error, the first NFSv3 added", spec: schemas.NFS3, name: "NFS3ERR_BADHANDLE", enumName: "nfsstat3", expected: 10001},
		{description: "NFSv3's read-only filesystem error", spec: schemas.NFS3, name: "NFS3ERR_ROFS", enumName: "nfsstat3", expected: 30},
		{description: "NFSv3's directory file type", spec: schemas.NFS3, name: "NF3DIR", enumName: "ftype3", expected: 2},
		{description: "NFSv3's symlink file type", spec: schemas.NFS3, name: "NF3LNK", enumName: "ftype3", expected: 5},
		{description: "the mount protocol's success", spec: schemas.NFS3, name: "MNT3_OK", enumName: "mountstat3", expected: 0},
		{description: "the mount protocol's invalid argument error", spec: schemas.NFS3, name: "MNT3ERR_INVAL", enumName: "mountstat3", expected: 22},
		{description: "NLM's denied status", spec: schemas.NLM, name: "NLM4_DENIED", enumName: "nlm4_stats", expected: 1},
		{description: "NLM's grace period status", spec: schemas.NLM, name: "NLM4_DENIED_GRACE_PERIOD", enumName: "nlm4_stats", expected: 4},
		{description: "NLM's stale file handle status", spec: schemas.NLM, name: "NLM4_STALE_FH", enumName: "nlm4_stats", expected: 7},
		{description: "portmap's reserved port boundary", spec: schemas.Portmap, name: "IPPORT_RESERVED", expected: 1024},
		{description: "portmap's GETPORT procedure number", spec: schemas.Portmap, name: "PMAPPROC_GETPORT", expected: 3},
		{description: "statd's longest string, from the kernel", spec: schemas.Statd, name: "SM_MAXSTRLEN", expected: 1024},
		{description: "statd's private cookie size, from the kernel", spec: schemas.Statd, name: "SM_PRIV_SIZE", expected: 16},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var v int64
			if tt.enumName != "" {
				v = enumMember(t, tt.spec, tt.enumName, tt.name)
			} else {
				var ok bool
				if v, ok = tt.spec.Consts[tt.name]; !ok {
					t.Fatalf("no constant %s in %s", tt.name, tt.spec.Name)
				}
			}
			if v != tt.expected {
				t.Fatalf("%s = %d, expected %d", tt.name, v, tt.expected)
			}
		})
	}
}

// enumMember is the value of a member of an enum.
func enumMember(t *testing.T, s *Spec, typeName, member string) int64 {
	t.Helper()
	typ, err := s.Lookup(typeName)
	if err != nil {
		t.Fatal(err)
	}
	if typ.Kind != KindEnum {
		t.Fatalf("%s is a %s, expected an enum", typeName, typ.Kind)
	}
	for i, n := range typ.Names {
		if n == member {
			return typ.Values[i]
		}
	}
	t.Fatalf("enum %s has no member %s", typeName, member)
	return 0
}
