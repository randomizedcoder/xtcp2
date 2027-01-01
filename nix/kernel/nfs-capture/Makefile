CFLAGS ?= -O2 -Wall -Wextra -Werror
nfs-lock: nfs-lock.c
	$(CC) $(CFLAGS) -o $@ $<
install: nfs-lock
	install -Dm755 -t $(out)/bin nfs-lock
