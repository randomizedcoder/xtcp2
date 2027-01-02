/*
 * The port mapper, version 2: its RPC language as RFC 1833 gives it in
 * section 3.1, "Port Mapper Protocol Specification (in RPC Language)".
 * Copied by hand, with the comments dropped.
 *
 * GETPORT's result is printed as "unsigned int"; to name it in a table it
 * is declared here as the type port. The procedure numbers and
 * IPPORT_RESERVED are added as constants: the RFC gives them as C
 * definitions beside the program.
 */

const PMAP_PORT = 111;   /* portmapper port number */

struct mapping {
	unsigned int prog;
	unsigned int vers;
	unsigned int prot;
	unsigned int port;
};

/* Supported values for the "prot" field */
const IPPROTO_TCP = 6;   /* protocol number for TCP/IP */
const IPPROTO_UDP = 17;  /* protocol number for UDP/IP */

/* A list of mappings; the RFC prints "struct *pmaplist", taken to mean
   this */
struct pmaplist {
	mapping map;
	struct pmaplist *next;
};

/* Arguments to callit */
struct call_args {
	unsigned int prog;
	unsigned int vers;
	unsigned int proc;
	opaque args<>;
};

/* Results of callit */
struct call_result {
	unsigned int port;
	opaque res<>;
};

typedef unsigned int port;

/* The procedure numbers and the reserved-port boundary, which RFC 1833
   section 3.1 gives as C definitions beside the program, not in the
   language: here so that they can be named */
const PMAPPROC_NULL    = 0;
const PMAPPROC_SET     = 1;
const PMAPPROC_UNSET   = 2;
const PMAPPROC_GETPORT = 3;
const PMAPPROC_DUMP    = 4;
const PMAPPROC_CALLIT  = 5;
const IPPORT_RESERVED  = 1024;   /* ports below it need privilege */
