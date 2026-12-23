CFLAGS ?= -O2 -Wall -Wextra -Werror
all: rawsend x25test
x25test: x25test.c
	$(CC) $(CFLAGS) -pthread -o $@ $<
rawsend: rawsend.c
	$(CC) $(CFLAGS) -o $@ $<
install: all
	install -Dm755 -t $(out)/bin rawsend x25test
