// SPDX-License-Identifier: GPL-2.0-only
// POSIX record locks over NFS. fcntl(2) locks are what the client turns into
// NLM_LOCK, NLM_TEST and NLM_UNLOCK on NFSv3 and into LOCK, LOCKT, LOCKU and
// FREE_STATEID on NFSv4.1; flock(2) is emulated in the local kernel and never
// reaches the server.
//
//   nfs-lock FILE            a child's read lock must conflict with the parent's
//                          write lock, and be granted once it is released
//   nfs-lock FILE wait       the child blocks on the read lock (F_SETLKW); the
//                          parent releases the write lock a second later and
//                          the child's lock is granted
//   nfs-lock FILE recalled  the same as the first, after opening the file and
//                          waiting for one line on stdin: an NFSv4.1 server
//                          delegates an open file to its only client, which
//                          then locks locally, so the caller recalls the
//                          delegation (by opening the file on the server)
//                          before saying go
//
// Each step prints a marker once the server has seen the matching request.
// Exits 1 when a step does not go as the protocol says it must.
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

#define LOCK_LEN 4096

enum { CONFLICT, WAIT, RECALLED };

static int lock_range(int fd, short type, int cmd)
{
	struct flock fl;

	memset(&fl, 0, sizeof(fl));
	fl.l_type = type;
	fl.l_whence = SEEK_SET;
	fl.l_start = 0;
	fl.l_len = LOCK_LEN;
	return fcntl(fd, cmd, &fl);
}

/* 0 when the lock conflicts as it must, 1 when it is granted anyway, 2 when
 * it fails for another reason. */
static int read_lock_conflicts(int fd)
{
	if (lock_range(fd, F_RDLCK, F_SETLK) == 0)
		return 1;
	return errno == EACCES || errno == EAGAIN ? 0 : 2;
}

/* 0 when the read lock is granted and released. */
static int read_lock_granted(int fd)
{
	if (lock_range(fd, F_RDLCK, F_SETLK) < 0)
		return 2;
	if (lock_range(fd, F_UNLCK, F_SETLK) < 0)
		return 3;
	return 0;
}

/* 0 when the blocking read lock is granted and released. */
static int read_lock_granted_blocking(int fd)
{
	if (lock_range(fd, F_RDLCK, F_SETLKW) < 0)
		return 2;
	if (lock_range(fd, F_UNLCK, F_SETLK) < 0)
		return 3;
	return 0;
}

/* 0 when F_GETLK reports the parent's write lock. */
static int read_lock_found(int fd)
{
	struct flock fl;

	memset(&fl, 0, sizeof(fl));
	fl.l_type = F_RDLCK;
	fl.l_whence = SEEK_SET;
	fl.l_start = 0;
	fl.l_len = LOCK_LEN;
	if (fcntl(fd, F_GETLK, &fl) < 0)
		return 2;
	return fl.l_type == F_WRLCK ? 0 : 1;
}

static int in_child(int fd, int (*fn)(int))
{
	int status;
	pid_t pid = fork();

	if (pid < 0) {
		perror("fork");
		return -1;
	}
	if (pid == 0)
		_exit(fn(fd));
	if (waitpid(pid, &status, 0) < 0) {
		perror("waitpid");
		return -1;
	}
	if (!WIFEXITED(status))
		return -1;
	return WEXITSTATUS(status);
}

/* The conflicting, tested, released and granted locks; the caller holds the
 * write lock. */
static int conflict_then_grant(int fd)
{
	int rc = in_child(fd, read_lock_conflicts);

	if (rc != 0) {
		fprintf(stderr, "the read lock did not conflict (child status %d)\n", rc);
		return 1;
	}
	puts("NFS_LOCK_CONFLICT");
	/* from a child: a process never conflicts with its own lock */
	rc = in_child(fd, read_lock_found);
	if (rc != 0) {
		fprintf(stderr, "F_GETLK did not find the write lock (%d)\n", rc);
		return 1;
	}
	puts("NFS_LOCK_TESTED");
	if (lock_range(fd, F_UNLCK, F_SETLK) < 0) {
		perror("unlock");
		return 1;
	}
	puts("NFS_LOCK_UNLOCKED");
	if (in_child(fd, read_lock_granted) != 0) {
		fprintf(stderr, "the read lock was not granted after the unlock\n");
		return 1;
	}
	puts("NFS_LOCK_GRANTED");
	return 0;
}

int main(int argc, char **argv)
{
	int fd, status;
	pid_t pid;
	char line[8];
	int mode = CONFLICT;

	if (argc < 2 || argc > 3) {
		fprintf(stderr, "usage: %s FILE [wait|recalled]\n", argv[0]);
		return 2;
	}
	if (argc == 3) {
		if (strcmp(argv[2], "wait") == 0)
			mode = WAIT;
		else if (strcmp(argv[2], "recalled") == 0)
			mode = RECALLED;
		else {
			fprintf(stderr, "usage: %s FILE [wait|recalled]\n", argv[0]);
			return 2;
		}
	}

	fd = open(argv[1], O_RDWR);
	if (fd < 0) {
		perror("open");
		return 1;
	}
	if (mode == RECALLED) {
		puts("NFS_LOCK_OPENED");
		fflush(stdout);
		if (fgets(line, sizeof(line), stdin) == NULL) {
			fprintf(stderr, "no go on stdin\n");
			return 1;
		}
	}
	if (lock_range(fd, F_WRLCK, F_SETLK) < 0) {
		perror("write lock");
		return 1;
	}
	puts("NFS_LOCK_LOCKED");

	if (mode != WAIT)
		return conflict_then_grant(fd);

	pid = fork();
	if (pid < 0) {
		perror("fork");
		return 1;
	}
	if (pid == 0)
		_exit(read_lock_granted_blocking(fd));
	sleep(1);
	if (lock_range(fd, F_UNLCK, F_SETLK) < 0) {
		perror("unlock");
		return 1;
	}
	puts("NFS_LOCK_UNLOCKED");
	if (waitpid(pid, &status, 0) < 0 || !WIFEXITED(status) || WEXITSTATUS(status) != 0) {
		fprintf(stderr, "the blocking read lock was not granted\n");
		return 1;
	}
	puts("NFS_LOCK_WAIT_GRANTED");
	return 0;
}
