/* LD_PRELOAD: append each netlink request ip sends to $NLDUMP as one hex line. */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/socket.h>
#include <sys/uio.h>

ssize_t sendmsg(int fd, const struct msghdr *msg, int flags)
{
	static ssize_t (*real)(int, const struct msghdr *, int);
	const char *path = getenv("NLDUMP");
	FILE *f;

	if (!real)
		real = dlsym(RTLD_NEXT, "sendmsg");
	if (path && (f = fopen(path, "a"))) {
		for (size_t i = 0; i < msg->msg_iovlen; i++) {
			const unsigned char *p = msg->msg_iov[i].iov_base;

			for (size_t j = 0; j < msg->msg_iov[i].iov_len; j++)
				fprintf(f, "%02x", p[j]);
		}
		fputc('\n', f);
		fclose(f);
	}
	return real(fd, msg, flags);
}
