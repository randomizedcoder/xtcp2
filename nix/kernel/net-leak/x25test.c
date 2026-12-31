// x25test KIND: table-driven checks of x25_accept() over lapbether on a veth
// pair. KIND is stock or fixed and selects the expected leak column.
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <linux/x25.h>
#include <pthread.h>
#include <sched.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/wait.h>
#include <unistd.h>

#define LISTEN_ADDR "1000"
#define CALLER_ADDR "2000"
#define KMEMLEAK "/sys/kernel/debug/kmemleak"
#define PARAMS "/sys/module/x25/parameters/"

static void on_alarm(int sig)
{
	(void)sig;
}

static const char *ename(int e)
{
	switch (e) {
	case 0: return "ok";
	case EINVAL: return "EINVAL";
	case EAGAIN: return "EAGAIN";
	case EINTR: return "EINTR";
	case ECONNREFUSED: return "ECONNREFUSED";
	case ENETUNREACH: return "ENETUNREACH";
	case EISCONN: return "EISCONN";
	default: return strerror(e);
	}
}

static int xsock(const char *addr)
{
	struct sockaddr_x25 sa = { .sx25_family = AF_X25 };
	int fd = socket(AF_X25, SOCK_SEQPACKET, 0);

	if (fd < 0)
		return -errno;
	snprintf(sa.sx25_addr.x25_addr, sizeof(sa.sx25_addr.x25_addr), "%s", addr);
	if (bind(fd, (struct sockaddr *)&sa, sizeof(sa)) < 0) {
		int e = errno;

		close(fd);
		return -e;
	}
	return fd;
}

static int xlisten(int backlog)
{
	int fd = xsock(LISTEN_ADDR);

	if (fd >= 0 && listen(fd, backlog) < 0) {
		int e = errno;

		close(fd);
		return -e;
	}
	return fd;
}

static int call_timeout = 20;

// Returns the connected fd, or -errno. An alarm bounds the wait.
static int xcall(void)
{
	struct sockaddr_x25 sa = { .sx25_family = AF_X25 };
	int fd = xsock(CALLER_ADDR), e;

	if (fd < 0)
		return fd;
	snprintf(sa.sx25_addr.x25_addr, sizeof(sa.sx25_addr.x25_addr), "%s", LISTEN_ADDR);
	alarm(call_timeout);
	e = connect(fd, (struct sockaddr *)&sa, sizeof(sa)) < 0 ? errno : 0;
	alarm(0);
	if (e) {
		close(fd);
		return -e;
	}
	return fd;
}

// accept() bounded by a receive timeout in ms; returns the fd or -errno.
static int xaccept(int fd, int ms)
{
	struct timeval tv = { .tv_sec = ms / 1000, .tv_usec = (ms % 1000) * 1000 };
	int a;

	setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
	a = accept(fd, NULL, NULL);
	return a < 0 ? -errno : a;
}

static const char *res(int fd)
{
	return ename(fd < 0 ? -fd : 0);
}

static void xclose(int fd)
{
	if (fd >= 0)
		close(fd);
}

static int read_int(const char *path)
{
	FILE *f = fopen(path, "r");
	int v = -1;

	if (!f)
		return -1;
	if (fscanf(f, "%d", &v) != 1)
		v = -1;
	fclose(f);
	return v;
}

static void write_str(const char *path, const char *s)
{
	int fd = open(path, O_WRONLY);

	if (fd < 0)
		return;
	if (write(fd, s, strlen(s)) < 0)
		perror(path);
	close(fd);
}

// Number of objects kmemleak reports after two scans.
static void t_accept_one(char *got, size_t len);

// Run a few ordinary calls on every CPU, so stale stack copies of an skb
// pointer from the row under test are overwritten before kmemleak scans.
static void scrub_stacks(void)
{
	cpu_set_t all, one;
	char scratch[128];

	if (sched_getaffinity(0, sizeof(all), &all) < 0)
		return;
	for (int cpu = 0; cpu < CPU_SETSIZE; cpu++) {
		if (!CPU_ISSET(cpu, &all))
			continue;
		CPU_ZERO(&one);
		CPU_SET(cpu, &one);
		if (sched_setaffinity(0, sizeof(one), &one) < 0)
			continue;
		for (int i = 0; i < 3; i++)
			t_accept_one(scratch, sizeof(scratch));
	}
	sched_setaffinity(0, sizeof(all), &all);
}

static int kmemleak_count(int show)
{
	char line[512];
	int n = 0, shown = 0;
	FILE *f;

	for (int round = 0; round < 4 && n == 0; round++) {
		sleep(5);
		scrub_stacks();
		write_str(KMEMLEAK, "scan");
		sleep(1);
		write_str(KMEMLEAK, "scan");
		f = fopen(KMEMLEAK, "r");
		if (!f)
			return -1;
		while (fgets(line, sizeof(line), f)) {
			if (!strncmp(line, "unreferenced object", 19))
				n++;
			if (show && shown++ < 60)
				printf("  | %s", line);
		}
		fclose(f);
	}
	return n;
}

static void t_accept_one(char *got, size_t len)
{
	int l = xlisten(5), c = xcall(), a = xaccept(l, 2000);

	snprintf(got, len, "connect=%s accept=%s", res(c), res(a));
	xclose(a); xclose(c); xclose(l);
}

static void t_accept_100(char *got, size_t len)
{
	int l = xlisten(5), ok = 0;

	for (int i = 0; i < 100; i++) {
		int c = xcall(), a = xaccept(l, 2000);

		ok += c >= 0 && a >= 0;
		xclose(a); xclose(c);
	}
	snprintf(got, len, "accepted=%d", ok);
	xclose(l);
}

static void t_accept_not_listening(char *got, size_t len)
{
	int s = xsock(LISTEN_ADDR);

	snprintf(got, len, "accept=%s", res(xaccept(s, 200)));
	xclose(s);
}

static void t_listen_on_connected(char *got, size_t len)
{
	int l = xlisten(5), c = xcall(), a = xaccept(l, 2000);
	int e = listen(c, 5) < 0 ? errno : 0;

	snprintf(got, len, "connect=%s listen=%s", res(c), ename(e));
	xclose(a); xclose(c); xclose(l);
}

static void t_listen_after_clear(char *got, size_t len)
{
	int l = xlisten(5), c = xcall(), a = xaccept(l, 2000), e, r;

	if (a >= 0 && send(a, "data", 4, 0) < 0)
		perror("send");
	usleep(200000);
	xclose(a);
	usleep(500000);
	e = listen(c, 5) < 0 ? errno : 0;
	r = xaccept(c, 200);
	snprintf(got, len, "connect=%s listen=%s accept=%s", res(c), ename(e), res(r));
	xclose(r); xclose(c); xclose(l);
}

static void backlog_case(char *got, size_t len, int backlog, int callers)
{
	int l = xlisten(backlog), c[4], accepts = 0, off = 0;

	for (int i = 0; i < callers; i++) {
		c[i] = xcall();
		off += snprintf(got + off, len - off, "c%d=%s ", i + 1, res(c[i]));
	}
	for (int i = 0; i < callers; i++) {
		int a = xaccept(l, 300);

		accepts += a >= 0;
		xclose(a);
	}
	snprintf(got + off, len - off, "accepts=%d", accepts);
	for (int i = 0; i < callers; i++)
		xclose(c[i]);
	xclose(l);
}

static void t_backlog_one(char *got, size_t len)
{
	backlog_case(got, len, 1, 3);
}

static void t_backlog_zero(char *got, size_t len)
{
	backlog_case(got, len, 0, 2);
}

static void t_accept_timeout(char *got, size_t len)
{
	int l = xlisten(5);

	snprintf(got, len, "accept=%s", res(xaccept(l, 200)));
	xclose(l);
}

static void t_accept_signal(char *got, size_t len)
{
	struct itimerval it = { .it_value = { .tv_usec = 300000 } };
	int l = xlisten(5), first, c, second;

	setitimer(ITIMER_REAL, &it, NULL);
	first = xaccept(l, 5000);
	c = xcall();
	second = xaccept(l, 2000);
	snprintf(got, len, "first=%s second=%s", res(first), res(second));
	xclose(first); xclose(second); xclose(c); xclose(l);
}

static void t_close_with_pending(char *got, size_t len)
{
	int l = xlisten(5), c1 = xcall(), c2 = xcall();

	xclose(l);
	usleep(500000);
	snprintf(got, len, "c1=%s c2=%s closed", res(c1), res(c2));
	xclose(c1); xclose(c2);
}

static int stress_listener = -1;
static volatile int stress_stop;
static pthread_mutex_t stress_lock = PTHREAD_MUTEX_INITIALIZER;

static void *stress_acceptor(void *arg)
{
	long n = 0;

	(void)arg;
	while (!stress_stop) {
		int l, a;

		pthread_mutex_lock(&stress_lock);
		l = stress_listener;
		pthread_mutex_unlock(&stress_lock);
		a = xaccept(l, 50);
		if (a >= 0) {
			n++;
			close(a);
		}
	}
	return (void *)n;
}

static void t_stress(char *got, size_t len)
{
	pthread_t th[2];
	pid_t kids[8];
	long accepted = 0;

	stress_stop = 0;
	stress_listener = xlisten(8);
	for (int i = 0; i < 8; i++) {
		kids[i] = fork();
		if (kids[i] == 0) {
			call_timeout = 1;
			for (;;)
				xclose(xcall());
		}
	}
	for (int i = 0; i < 2; i++)
		pthread_create(&th[i], NULL, stress_acceptor, NULL);
	for (int i = 0; i < 40; i++) {
		int old, fresh;

		usleep(500000);
		pthread_mutex_lock(&stress_lock);
		old = stress_listener;
		stress_listener = -1;
		pthread_mutex_unlock(&stress_lock);
		xclose(old);
		fresh = xlisten(8);
		pthread_mutex_lock(&stress_lock);
		stress_listener = fresh;
		pthread_mutex_unlock(&stress_lock);
	}
	stress_stop = 1;
	for (int i = 0; i < 2; i++) {
		void *r;

		pthread_join(th[i], &r);
		accepted += (long)r;
	}
	for (int i = 0; i < 8; i++) {
		kill(kids[i], SIGKILL);
		waitpid(kids[i], NULL, 0);
	}
	xclose(stress_listener);
	printf("  | stress: %ld calls accepted over 20 s\n", accepted);
	snprintf(got, len, "accepted_some=%d", accepted > 0);
	sleep(2);
}

// The accept runs in a child that exits, so no stale pointer to the skb
// stays on a task stack and hides it from kmemleak.
static void t_forced_null_sk(char *got, size_t len)
{
	int l, c, a = -ECHILD, st = 0;
	pid_t kid;

	write_str(PARAMS "bn2_force_null_sk", "1");
	l = xlisten(5);
	c = xcall();
	kid = fork();
	if (kid == 0) {
		a = xaccept(l, 2000);
		_exit(a < 0 ? -a : 0);
	}
	if (kid > 0 && waitpid(kid, &st, 0) == kid && WIFEXITED(st))
		a = -WEXITSTATUS(st);
	write_str(PARAMS "bn2_force_null_sk", "0");
	snprintf(got, len, "connect=%s accept=%s", res(c), res(a));
	xclose(c); xclose(l);
}

struct tcase {
	const char *id;
	const char *kind;
	const char *description;
	void (*run)(char *got, size_t len);
	int needs_debug;
	const char *expected;
	int expected_null_seen;
	int expected_leak_stock;
	int expected_leak_fixed;
};

static const struct tcase cases[] = {
	{ "X01", "positive", "bind, listen, one caller, accept",
	  t_accept_one, 0, "connect=ok accept=ok", 0, 0, 0 },
	{ "X02", "positive", "100 call and accept cycles",
	  t_accept_100, 0, "accepted=100", 0, 0, 0 },
	{ "X03", "negative", "accept on a socket that never listened",
	  t_accept_not_listening, 0, "accept=EINVAL", 0, 0, 0 },
	{ "X04", "negative", "listen on a connected socket",
	  t_listen_on_connected, 0, "connect=ok listen=EINVAL", 0, 0, 0 },
	{ "X05", "negative", "peer clears a connection with data queued, then listen and accept",
	  t_listen_after_clear, 0, "connect=ok listen=EINVAL accept=EINVAL", 0, 0, 0 },
	{ "X06", "boundary", "backlog 1, three callers",
	  t_backlog_one, 0, "c1=ok c2=ok c3=ECONNREFUSED accepts=2", 0, 0, 0 },
	{ "X07", "boundary", "backlog 0, two callers",
	  t_backlog_zero, 0, "c1=ok c2=ECONNREFUSED accepts=1", 0, 0, 0 },
	{ "X08", "boundary", "accept with a 200 ms timeout on an empty queue",
	  t_accept_timeout, 0, "accept=EAGAIN", 0, 0, 0 },
	{ "X09", "corner", "accept interrupted by a signal, then a call arrives",
	  t_accept_signal, 0, "first=EINTR second=ok", 0, 0, 0 },
	{ "X10", "corner", "listener closed with two calls pending",
	  t_close_with_pending, 0, "c1=ok c2=ok closed", 0, 0, 0 },
	// X12 runs before the stress row, which leaves the link busy.
	{ "X12", "forced", "debug knob clears skb->sk before the check (not reachable otherwise)",
	  t_forced_null_sk, 1, "connect=ok accept=EINVAL", 1, 1, 0 },
	{ "X11", "corner", "20 s of 8 callers, 2 acceptors and a listener reopened every 0.5 s",
	  t_stress, 0, "accepted_some=1", 0, 0, 0 },
};

static int add_route(void)
{
	struct x25_route_struct rt = { .sigdigits = 1 };
	int fd = socket(AF_X25, SOCK_SEQPACKET, 0), e;

	if (fd < 0)
		return -errno;
	strcpy(rt.address.x25_addr, "1");
	strcpy(rt.device, "lapb0");
	e = ioctl(fd, SIOCADDRT, &rt) < 0 ? errno : 0;
	close(fd);
	return e == EEXIST ? 0 : -e;
}

int main(int argc, char **argv)
{
	struct sigaction sa = { .sa_handler = on_alarm };
	int fixed, debug, pass = 0, fail = 0, skip = 0, r;

	if (argc != 2 || (strcmp(argv[1], "stock") && strcmp(argv[1], "fixed"))) {
		fprintf(stderr, "usage: x25test stock|fixed\n");
		return 2;
	}
	setvbuf(stdout, NULL, _IOLBF, 0);
	fixed = !strcmp(argv[1], "fixed");
	debug = read_int(PARAMS "bn2_null_seen") >= 0;
	sigaction(SIGALRM, &sa, NULL);
	r = add_route();
	if (r) {
		printf("NETLEAK_HARNESS_FAIL: SIOCADDRT: %s\n", strerror(-r));
		return 1;
	}
	for (size_t i = 0; i < sizeof(cases) / sizeof(cases[0]); i++) {
		const struct tcase *t = &cases[i];
		int want_leak = fixed ? t->expected_leak_fixed : t->expected_leak_stock;
		char got[256] = "", want[320], have[320];
		int before, seen = 0, deq = 0, leaks;

		if (t->needs_debug && !debug) {
			printf("SKIP %s %s: %s: needs the debug kernel\n", t->id, t->kind,
			       t->description);
			skip++;
			continue;
		}
		write_str(KMEMLEAK, "clear");
		before = read_int(PARAMS "bn2_null_seen");
		deq = read_int(PARAMS "bn2_dequeued");
		t->run(got, sizeof(got));
		if (debug) {
			seen = read_int(PARAMS "bn2_null_seen") - before;
			deq = read_int(PARAMS "bn2_dequeued") - deq;
		}
		leaks = kmemleak_count(1);
		if (debug) {
			snprintf(want, sizeof(want), "%s null_seen=%d leak=%d", t->expected,
				 t->expected_null_seen, want_leak);
			snprintf(have, sizeof(have), "%s null_seen=%d leak=%d", got, seen,
				 leaks > 0);
		} else {
			snprintf(want, sizeof(want), "%s leak=%d", t->expected, want_leak);
			snprintf(have, sizeof(have), "%s leak=%d", got, leaks > 0);
		}
		r = !strcmp(want, have);
		printf("%s %s %s: %s: expected [%s], got [%s] (kmemleak objects=%d, dequeued=%d)\n",
		       r ? "PASS" : "FAIL", t->id, t->kind, t->description, want, have,
		       leaks, deq);
		pass += r;
		fail += !r;
		write_str(KMEMLEAK, "clear");
		usleep(300000);
	}
	printf("NETLEAK_X25_SUMMARY kind=%s debug=%d pass=%d fail=%d skip=%d\n", argv[1],
	       debug, pass, fail, skip);
	return fail != 0;
}
