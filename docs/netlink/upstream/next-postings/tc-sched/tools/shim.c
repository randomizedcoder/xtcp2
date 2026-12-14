/* LD_PRELOAD shim: replace the first RTM_NEWQDISC/RTM_NEWTCLASS dump reply with the record in $TCREC */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <linux/netlink.h>

static char fake[32768];
static int fakelen, done;

ssize_t recvmsg(int fd, struct msghdr *msg, int flags)
{
	static ssize_t (*real)(int, struct msghdr *, int);
	struct nlmsghdr *h, *f = (struct nlmsghdr *)fake, *d;
	char peek[32768];
	struct iovec iov = { peek, sizeof(peek) };
	struct msghdr pm = { .msg_iov = &iov, .msg_iovlen = 1 };
	const char *rec = getenv("TCREC");
	ssize_t n;
	FILE *fp;

	if (!real)
		real = dlsym(RTLD_NEXT, "recvmsg");
	if (!rec || done)
		return real(fd, msg, flags);
	if (!fakelen) {
		n = real(fd, &pm, MSG_PEEK);
		h = (struct nlmsghdr *)peek;
		fp = fopen(rec, "r");
		if (n < (ssize_t)sizeof(*h) || !fp)
			return real(fd, msg, flags);
		fakelen = fread(fake, 1, sizeof(fake) - 64, fp);
		fclose(fp);
		if (h->nlmsg_type != f->nlmsg_type) {
			fakelen = 0;
			return real(fd, msg, flags);
		}
		f->nlmsg_seq = h->nlmsg_seq;
		f->nlmsg_pid = h->nlmsg_pid;
		f->nlmsg_flags = NLM_F_MULTI;
		fakelen = NLMSG_ALIGN(fakelen);
		d = (struct nlmsghdr *)(fake + fakelen);
		d->nlmsg_len = NLMSG_LENGTH(4);
		d->nlmsg_type = NLMSG_DONE;
		d->nlmsg_flags = NLM_F_MULTI;
		d->nlmsg_seq = h->nlmsg_seq;
		d->nlmsg_pid = h->nlmsg_pid;
		fakelen += NLMSG_ALIGN(d->nlmsg_len);
	}
	n = fakelen;
	if (msg->msg_iovlen && (size_t)n > msg->msg_iov[0].iov_len)
		n = msg->msg_iov[0].iov_len;
	if (msg->msg_iovlen && msg->msg_iov[0].iov_base)
		memcpy(msg->msg_iov[0].iov_base, fake, n);
	if (msg->msg_name) {
		struct sockaddr_nl a = { .nl_family = AF_NETLINK };

		memcpy(msg->msg_name, &a, sizeof(a));
		msg->msg_namelen = sizeof(a);
	}
	msg->msg_flags = 0;
	if (!(flags & MSG_PEEK))
		done = 1;
	return (flags & MSG_TRUNC) ? fakelen : n;
}
