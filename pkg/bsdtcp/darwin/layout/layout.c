// layout.c — the C oracle for the net.inet.tcp.pcblist_n record layout.
//
// The kernel writes these structs straight into the sysctl reply, so the Go
// decoder in pkg/bsdtcp must read every field at the offset the C compiler
// gives it. The SDK does not ship the _n structs (they are PRIVATE in XNU), so
// this file declares them verbatim from the XNU source:
//
//   bsd/sys/socketvar.h   struct xsocket_n, xsockbuf_n, xsockstat_n, data_stats
//   bsd/netinet/in_pcb.h  struct xinpcb_n, xinpgen, in_addr_4in6
//   bsd/netinet/tcp_var.h struct xtcpcb_n, TCP_RTT_SHIFT, TCP_RTTVAR_SHIFT
//   (xnu-12377.121.6; the layout has not changed since it was introduced, and
//   the kernel confirms every record's length in its xgn_len/xi_len header at
//   runtime — pkg/bsdtcp rejects a record whose length disagrees.)
//
// Build and run on macOS (both ABIs; the layout is identical because every
// struct is under #pragma pack(4) and none holds a pointer):
//
//   cc -arch arm64   layout.c -o layout-arm64 && ./layout-arm64
//   cc -arch x86_64  layout.c -o layout-x86_64 && ./layout-x86_64
//
// Output is `sizeof <struct> = <n>` then `<struct>.<field> <offset> <size>`
// per field, in declaration order — the same lines `xtcp2-mac layout` prints
// from the Go constants, which is what the bsdtcp-layout nix check diffs.
//
// To refresh after an XNU update: diff the struct declarations in the XNU
// headers cited above against this file, update, run on the new macOS, and
// compare with `xtcp2-mac layout`.
#include <stddef.h>
#include <stdio.h>
#include <sys/types.h>
#include <netinet/in.h>

#pragma pack(4)

/* tcp.h: sequence numbers and RFC 1644 connection counts are 32-bit. */
typedef __uint32_t tcp_seq;
typedef __uint32_t tcp_cc;
typedef u_quad_t inp_gen_t;
typedef u_quad_t so_gen_t;

#define TCPT_NTIMERS_EXT 4
#define SO_TC_STATS_MAX 4

/* Every record, and the xinpgen header/trailer, starts with this header. */
struct xgn_hdr {
	u_int32_t       xgn_len;        /* length of this record */
	u_int16_t       xgn_kind;       /* XSO_* */
	u_int16_t       xgn_pad;        /* zero */
};

/* in_pcb.h: the IPv4 form of an address in a 16-byte IPv6 slot. */
struct in_addr_4in6 {
	u_int32_t       ia46_pad32[3];
	struct in_addr ia46_addr4;
};

/* socketvar.h */
struct data_stats {
	u_int64_t       rxpackets;
	u_int64_t       rxbytes;
	u_int64_t       txpackets;
	u_int64_t       txbytes;
};

struct xsocket_n {
	u_int32_t               xso_len;
	u_int32_t               xso_kind;
	u_int64_t               xso_so;
	short                   so_type;
	u_int32_t               so_options;
	short                   so_linger;
	short                   so_state;
	u_int64_t               so_pcb;
	int                     xso_protocol;
	int                     xso_family;
	short                   so_qlen;
	short                   so_incqlen;
	short                   so_qlimit;
	short                   so_timeo;
	u_short                 so_error;
	pid_t                   so_pgid;
	u_int32_t               so_oobmark;
	uid_t                   so_uid;
	pid_t                   so_last_pid;
	pid_t                   so_e_pid;
	so_gen_t                so_gencnt;
	u_int32_t               so_flags;
	u_int32_t               so_flags1;
	int32_t                 so_usecount;
	int32_t                 so_retaincnt;
	u_int32_t               xso_filter_flags;
};

struct xsockbuf_n {
	u_int32_t               xsb_len;
	u_int32_t               xsb_kind;
	u_int32_t               sb_cc;
	u_int32_t               sb_hiwat;
	u_int32_t               sb_mbcnt;
	u_int32_t               sb_mbmax;
	int32_t                 sb_lowat;
	short                   sb_flags;
	short                   sb_timeo;
};

struct xsockstat_n {
	u_int32_t               xst_len;
	u_int32_t               xst_kind;
	struct data_stats       xst_tc_stats[SO_TC_STATS_MAX];
};

/* in_pcb.h */
struct xinpcb_n {
	u_int32_t       xi_len;
	u_int32_t       xi_kind;
	u_int64_t       xi_inpp;
	u_short         inp_fport;
	u_short         inp_lport;
	u_int64_t       inp_ppcb;
	inp_gen_t       inp_gencnt;
	int             inp_flags;
	u_int32_t       inp_flow;
	u_char          inp_vflag;
	u_char          inp_ip_ttl;
	u_char          inp_ip_p;
	union {
		struct in_addr_4in6     inp46_foreign;
		struct in6_addr        inp6_foreign;
	} inp_dependfaddr;
	union {
		struct in_addr_4in6     inp46_local;
		struct in6_addr        inp6_local;
	} inp_dependladdr;
	struct {
		u_char  inp4_ip_tos;
	} inp_depend4;
	struct {
		u_int8_t inp6_hlim;
		int     inp6_cksum;
		u_short inp6_ifindex;
		short   inp6_hops;
	} inp_depend6;
	u_int32_t               inp_flowhash;
	u_int32_t       inp_flags2;
};

struct xinpgen {
	u_int32_t       xig_len;
	u_int           xig_count;
	inp_gen_t       xig_gen;
	so_gen_t        xig_sogen;
};

/* tcp_var.h */
struct xtcpcb_n {
	u_int32_t               xt_len;
	u_int32_t               xt_kind;

	u_int64_t t_segq;
	int     t_dupacks;

	int t_timer[TCPT_NTIMERS_EXT];

	int     t_state;
	u_int   t_flags;

	int     t_force;

	tcp_seq snd_una;
	tcp_seq snd_max;
	tcp_seq snd_nxt;
	tcp_seq snd_up;

	tcp_seq snd_wl1;
	tcp_seq snd_wl2;
	tcp_seq iss;
	tcp_seq irs;

	tcp_seq rcv_nxt;
	tcp_seq rcv_adv;
	u_int32_t rcv_wnd;
	tcp_seq rcv_up;

	u_int32_t snd_wnd;
	u_int32_t snd_cwnd;
	u_int32_t snd_ssthresh;
	u_int   t_maxopd;

	u_int32_t t_rcvtime;
	u_int32_t t_starttime;
	int     t_rtttime;
	tcp_seq t_rtseq;

	int     t_rxtcur;
	u_int   t_maxseg;
	int     t_srtt;
	int     t_rttvar;

	int     t_rxtshift;
	u_int   t_rttmin;
	u_int32_t t_rttupdated;
	u_int32_t max_sndwnd;

	int     t_softerror;
	char    t_oobflags;
	char    t_iobc;
	u_char  snd_scale;
	u_char  rcv_scale;
	u_char  request_r_scale;
	u_char  requested_s_scale;
	u_int32_t ts_recent;

	u_int32_t ts_recent_age;
	tcp_seq last_ack_sent;
	tcp_cc  cc_send;
	tcp_cc  cc_recv;
	tcp_seq snd_recover;
	u_int32_t snd_cwnd_prev;
	u_int32_t snd_ssthresh_prev;
};

#pragma pack()

#define SIZEOF(s) printf("sizeof " #s " = %zu\n", sizeof(struct s))
#define FIELD(s, f) \
	printf(#s "." #f " %zu %zu\n", offsetof(struct s, f), sizeof(((struct s *)0)->f))

int
main(void)
{
	SIZEOF(xinpgen);
	FIELD(xinpgen, xig_len);
	FIELD(xinpgen, xig_count);
	FIELD(xinpgen, xig_gen);
	FIELD(xinpgen, xig_sogen);

	SIZEOF(xsocket_n);
	FIELD(xsocket_n, xso_len);
	FIELD(xsocket_n, xso_kind);
	FIELD(xsocket_n, xso_so);
	FIELD(xsocket_n, so_type);
	FIELD(xsocket_n, so_options);
	FIELD(xsocket_n, so_linger);
	FIELD(xsocket_n, so_state);
	FIELD(xsocket_n, so_pcb);
	FIELD(xsocket_n, xso_protocol);
	FIELD(xsocket_n, xso_family);
	FIELD(xsocket_n, so_qlen);
	FIELD(xsocket_n, so_incqlen);
	FIELD(xsocket_n, so_qlimit);
	FIELD(xsocket_n, so_timeo);
	FIELD(xsocket_n, so_error);
	FIELD(xsocket_n, so_pgid);
	FIELD(xsocket_n, so_oobmark);
	FIELD(xsocket_n, so_uid);
	FIELD(xsocket_n, so_last_pid);
	FIELD(xsocket_n, so_e_pid);
	FIELD(xsocket_n, so_gencnt);
	FIELD(xsocket_n, so_flags);
	FIELD(xsocket_n, so_flags1);
	FIELD(xsocket_n, so_usecount);
	FIELD(xsocket_n, so_retaincnt);
	FIELD(xsocket_n, xso_filter_flags);

	SIZEOF(xsockbuf_n);
	FIELD(xsockbuf_n, xsb_len);
	FIELD(xsockbuf_n, xsb_kind);
	FIELD(xsockbuf_n, sb_cc);
	FIELD(xsockbuf_n, sb_hiwat);
	FIELD(xsockbuf_n, sb_mbcnt);
	FIELD(xsockbuf_n, sb_mbmax);
	FIELD(xsockbuf_n, sb_lowat);
	FIELD(xsockbuf_n, sb_flags);
	FIELD(xsockbuf_n, sb_timeo);

	SIZEOF(xsockstat_n);
	FIELD(xsockstat_n, xst_len);
	FIELD(xsockstat_n, xst_kind);
	FIELD(xsockstat_n, xst_tc_stats);

	SIZEOF(xinpcb_n);
	FIELD(xinpcb_n, xi_len);
	FIELD(xinpcb_n, xi_kind);
	FIELD(xinpcb_n, xi_inpp);
	FIELD(xinpcb_n, inp_fport);
	FIELD(xinpcb_n, inp_lport);
	FIELD(xinpcb_n, inp_ppcb);
	FIELD(xinpcb_n, inp_gencnt);
	FIELD(xinpcb_n, inp_flags);
	FIELD(xinpcb_n, inp_flow);
	FIELD(xinpcb_n, inp_vflag);
	FIELD(xinpcb_n, inp_ip_ttl);
	FIELD(xinpcb_n, inp_ip_p);
	FIELD(xinpcb_n, inp_dependfaddr);
	FIELD(xinpcb_n, inp_dependladdr);
	FIELD(xinpcb_n, inp_depend4);
	FIELD(xinpcb_n, inp_depend6);
	FIELD(xinpcb_n, inp_flowhash);
	FIELD(xinpcb_n, inp_flags2);

	SIZEOF(xtcpcb_n);
	FIELD(xtcpcb_n, xt_len);
	FIELD(xtcpcb_n, xt_kind);
	FIELD(xtcpcb_n, t_segq);
	FIELD(xtcpcb_n, t_dupacks);
	FIELD(xtcpcb_n, t_timer);
	FIELD(xtcpcb_n, t_state);
	FIELD(xtcpcb_n, t_flags);
	FIELD(xtcpcb_n, t_force);
	FIELD(xtcpcb_n, snd_una);
	FIELD(xtcpcb_n, snd_max);
	FIELD(xtcpcb_n, snd_nxt);
	FIELD(xtcpcb_n, snd_up);
	FIELD(xtcpcb_n, snd_wl1);
	FIELD(xtcpcb_n, snd_wl2);
	FIELD(xtcpcb_n, iss);
	FIELD(xtcpcb_n, irs);
	FIELD(xtcpcb_n, rcv_nxt);
	FIELD(xtcpcb_n, rcv_adv);
	FIELD(xtcpcb_n, rcv_wnd);
	FIELD(xtcpcb_n, rcv_up);
	FIELD(xtcpcb_n, snd_wnd);
	FIELD(xtcpcb_n, snd_cwnd);
	FIELD(xtcpcb_n, snd_ssthresh);
	FIELD(xtcpcb_n, t_maxopd);
	FIELD(xtcpcb_n, t_rcvtime);
	FIELD(xtcpcb_n, t_starttime);
	FIELD(xtcpcb_n, t_rtttime);
	FIELD(xtcpcb_n, t_rtseq);
	FIELD(xtcpcb_n, t_rxtcur);
	FIELD(xtcpcb_n, t_maxseg);
	FIELD(xtcpcb_n, t_srtt);
	FIELD(xtcpcb_n, t_rttvar);
	FIELD(xtcpcb_n, t_rxtshift);
	FIELD(xtcpcb_n, t_rttmin);
	FIELD(xtcpcb_n, t_rttupdated);
	FIELD(xtcpcb_n, max_sndwnd);
	FIELD(xtcpcb_n, t_softerror);
	FIELD(xtcpcb_n, t_oobflags);
	FIELD(xtcpcb_n, t_iobc);
	FIELD(xtcpcb_n, snd_scale);
	FIELD(xtcpcb_n, rcv_scale);
	FIELD(xtcpcb_n, request_r_scale);
	FIELD(xtcpcb_n, requested_s_scale);
	FIELD(xtcpcb_n, ts_recent);
	FIELD(xtcpcb_n, ts_recent_age);
	FIELD(xtcpcb_n, last_ack_sent);
	FIELD(xtcpcb_n, cc_send);
	FIELD(xtcpcb_n, cc_recv);
	FIELD(xtcpcb_n, snd_recover);
	FIELD(xtcpcb_n, snd_cwnd_prev);
	FIELD(xtcpcb_n, snd_ssthresh_prev);

	return 0;
}
