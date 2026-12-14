// SPDX-License-Identifier: GPL-2.0
/* Time TCP inet_diag dumps without decoding them.
 *
 * A dump callback runs in the reader's recvmsg(), so this process's system
 * time is the kernel's cost of the dump. One JSON line per dump.
 */
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <getopt.h>
#include <linux/inet_diag.h>
#include <linux/netlink.h>
#include <linux/sock_diag.h>
#include <netinet/in.h>
#include <sched.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#ifndef SOCK_DIAG_BY_FAMILY_ALL_NETNS
#define SOCK_DIAG_BY_FAMILY_ALL_NETNS 22
#endif

struct sample {
	uint64_t wall_ns, cpu_ns, sys_ns, user_ns;
	uint64_t records, bytes, recvs;
};

static uint64_t clock_ns(clockid_t id)
{
	struct timespec ts;

	clock_gettime(id, &ts);
	return ts.tv_sec * 1000000000ull + ts.tv_nsec;
}

static uint64_t now_ns(void)
{
	return clock_ns(CLOCK_MONOTONIC);
}

static uint64_t tv_ns(const struct timeval *tv)
{
	return tv->tv_sec * 1000000000ull + tv->tv_usec * 1000ull;
}

static void die(const char *what)
{
	perror(what);
	exit(1);
}

static void dump_once(int fd, int command, int family, uint32_t states,
		      int ext, char *buf, size_t bufsize, struct sample *s)
{
	struct {
		struct nlmsghdr nlh;
		struct inet_diag_req_v2 req;
	} msg = {
		.nlh = {
			.nlmsg_len = sizeof(msg),
			.nlmsg_type = command,
			.nlmsg_flags = NLM_F_REQUEST | NLM_F_DUMP,
			.nlmsg_seq = 1,
		},
		.req = {
			.sdiag_family = family,
			.sdiag_protocol = IPPROTO_TCP,
			.idiag_ext = ext,
			.idiag_states = states,
		},
	};
	struct rusage before, after;
	uint64_t start, cpu;

	memset(s, 0, sizeof(*s));
	getrusage(RUSAGE_SELF, &before);
	/* rusage is tick-granular on some configs; this clock is not. */
	cpu = clock_ns(CLOCK_PROCESS_CPUTIME_ID);
	start = now_ns();
	if (send(fd, &msg, sizeof(msg), 0) != sizeof(msg))
		die("send");

	for (;;) {
		ssize_t len = recv(fd, buf, bufsize, 0);
		struct nlmsghdr *nlh = (struct nlmsghdr *)buf;

		if (len < 0)
			die("recv");
		s->recvs++;
		s->bytes += len;
		for (; NLMSG_OK(nlh, len); nlh = NLMSG_NEXT(nlh, len)) {
			if (nlh->nlmsg_type == NLMSG_DONE)
				goto done;
			if (nlh->nlmsg_type == NLMSG_ERROR) {
				struct nlmsgerr *err = NLMSG_DATA(nlh);

				errno = -err->error;
				die("dump");
			}
			s->records++;
		}
	}
done:
	s->wall_ns = now_ns() - start;
	s->cpu_ns = clock_ns(CLOCK_PROCESS_CPUTIME_ID) - cpu;
	getrusage(RUSAGE_SELF, &after);
	s->sys_ns = tv_ns(&after.ru_stime) - tv_ns(&before.ru_stime);
	s->user_ns = tv_ns(&after.ru_utime) - tv_ns(&before.ru_utime);
}

int main(int argc, char **argv)
{
	static const struct option opts[] = {
		{ "global", no_argument, NULL, 'g' },
		{ "family", required_argument, NULL, 'f' },
		{ "states", required_argument, NULL, 's' },
		{ "ext", required_argument, NULL, 'e' },
		{ "rcvbuf", required_argument, NULL, 'r' },
		{ "bufsize", required_argument, NULL, 'b' },
		{ "repeat", required_argument, NULL, 'n' },
		{ "warmup", required_argument, NULL, 'w' },
		{ "seconds", required_argument, NULL, 't' },
		{ "label", required_argument, NULL, 'l' },
		{ "setns", required_argument, NULL, 'N' },
		{ }
	};
	int command = SOCK_DIAG_BY_FAMILY, family = AF_INET, ext = 2;
	int repeat = 10, warmup = 2, rcvbuf = 0, seconds = 0, opt, fd, i;
	uint32_t states = 0xffffffff;
	size_t bufsize = 1 << 20;
	const char *label = "";
	struct sample s;
	char *buf;

	while ((opt = getopt_long(argc, argv, "", opts, NULL)) != -1) {
		switch (opt) {
		case 'g': command = SOCK_DIAG_BY_FAMILY_ALL_NETNS; break;
		case 'f': family = atoi(optarg) == 6 ? AF_INET6 : AF_INET; break;
		case 's': states = strtoul(optarg, NULL, 0); break;
		case 'e': ext = atoi(optarg); break;
		case 'r': rcvbuf = atoi(optarg); break;
		case 'b': bufsize = strtoul(optarg, NULL, 0); break;
		case 'n': repeat = atoi(optarg); break;
		case 'w': warmup = atoi(optarg); break;
		case 't': seconds = atoi(optarg); break;
		case 'l': label = optarg; break;
		case 'N':
			fd = open(optarg, O_RDONLY | O_CLOEXEC);
			if (fd < 0 || setns(fd, CLONE_NEWNET))
				die("setns");
			close(fd);
			break;
		default: return 2;
		}
	}

	buf = malloc(bufsize);
	fd = socket(AF_NETLINK, SOCK_RAW | SOCK_CLOEXEC, NETLINK_SOCK_DIAG);
	if (!buf || fd < 0)
		die("setup");
	if (rcvbuf && setsockopt(fd, SOL_SOCKET, SO_RCVBUFFORCE, &rcvbuf,
				 sizeof(rcvbuf)))
		die("SO_RCVBUFFORCE");

	if (seconds) {
		/* Poll flat out, as load for a data-path latency measurement. */
		uint64_t end = now_ns() + seconds * 1000000000ull;
		uint64_t dumps = 0, records = 0, cpu_ns = 0;

		while (now_ns() < end) {
			dump_once(fd, command, family, states, ext, buf,
				  bufsize, &s);
			dumps++;
			records += s.records;
			cpu_ns += s.cpu_ns;
		}
		printf("INET_DIAG_BENCH_LOAD {\"label\":\"%s\",\"seconds\":%d,"
		       "\"dumps\":%llu,\"records\":%llu,\"cpu_ns\":%llu}\n",
		       label, seconds, (unsigned long long)dumps,
		       (unsigned long long)records,
		       (unsigned long long)cpu_ns);
		return 0;
	}

	for (i = -warmup; i < repeat; i++) {
		dump_once(fd, command, family, states, ext, buf, bufsize, &s);
		if (i < 0)
			continue;
		printf("INET_DIAG_BENCH_SAMPLE {\"label\":\"%s\",\"round\":%d,"
		       "\"global\":%d,\"family\":%d,\"wall_ns\":%llu,"
		       "\"cpu_ns\":%llu,\"sys_ns\":%llu,\"user_ns\":%llu,\"records\":%llu,"
		       "\"bytes\":%llu,\"recvs\":%llu}\n",
		       label, i, command == SOCK_DIAG_BY_FAMILY_ALL_NETNS,
		       family == AF_INET6 ? 6 : 4,
		       (unsigned long long)s.wall_ns,
		       (unsigned long long)s.cpu_ns,
		       (unsigned long long)s.sys_ns,
		       (unsigned long long)s.user_ns,
		       (unsigned long long)s.records,
		       (unsigned long long)s.bytes,
		       (unsigned long long)s.recvs);
	}
	return 0;
}
