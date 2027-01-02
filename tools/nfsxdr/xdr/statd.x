/*
 * The Network Status Monitor protocol (program 100024, version 1), as the
 * Linux client encodes it: there is no RFC for it, and the kernel's own
 * encoders in fs/nfsd's peer, fs/lockd/mon.c of the pinned source tree,
 * are the definition this walker follows. encode_mon_id, encode_priv,
 * nsm_xdr_dec_stat_res and nsm_xdr_dec_stat give each of these its shape.
 */

const SM_MAXSTRLEN = 1024;  /* maximum length of a string, as the kernel
                               limits it (SM_MAXSTRLEN) */
const SM_PRIV_SIZE = 16;    /* the private part of a MONITOR call */

/* "mon_name" names the host to be monitored. */
typedef string mon_name<SM_MAXSTRLEN>;

/* "my_id" names the caller: its hostname, and the RPC program, version
   and procedure it wants called back. */
struct my_id {
	mon_name     my_name;
	int          my_prog;
	int          my_vers;
	int          my_proc;
};

/* The arguments of MONITOR and UNMONITOR, less the private part. */
struct mon_id {
	mon_name     mon_name;
	my_id        my_id;
};

/* MONITOR's arguments. */
struct mon {
	mon_id       mon_id;
	opaque       priv[SM_PRIV_SIZE];
};

/* The kernel's nsm_res: what MONITOR and UNMONITOR answer. */
struct sm_stat_res {
	int          status;
	int          state;
};

/* What UNMONITOR answers (the kernel's nsm_xdr_dec_stat reads one). */
struct sm_stat {
	int          state;
};

/* SM_NOTIFY's arguments: a call from the server's status monitor, naming
   the host whose state changed (the kernel's lockd_reboot). */
struct status {
	mon_name     mon_name;
	int          state;
};
