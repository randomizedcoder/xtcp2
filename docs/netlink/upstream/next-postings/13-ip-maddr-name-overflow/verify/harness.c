/* the struct and the conversion of read_igmp() in ip/ipmaddr.c, on the line
 * /proc/net/igmp prints for a 15-character device name */
#include <stdio.h>
#include <stddef.h>
#include <string.h>
#include <net/if.h>
typedef struct { unsigned short flags, bytelen; short bitlen; unsigned short family; unsigned data[64]; } inet_prefix;
struct ma_info { struct ma_info *next; int index; int users; char *features; char name[IFNAMSIZ]; inet_prefix addr; };
int main(int argc, char **argv)
{
	struct ma_info m;
	const char *line = "5\ta23456789012345:     1      V3\n";

	memset(&m, 0xff, sizeof(m));
	sscanf(line, argc > 1 ? "%d%15s" : "%d%s", &m.index, m.name);
	printf("fmt %s: offsetof(addr)-offsetof(name)=%zu strlen(name)=%zu addr.flags=0x%04x\n",
	       argc > 1 ? "%15s" : "%s", offsetof(struct ma_info, addr) - offsetof(struct ma_info, name),
	       strnlen(m.name, 32), m.addr.flags);
	return 0;
}
