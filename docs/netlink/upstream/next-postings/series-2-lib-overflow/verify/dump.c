/* dump.c: read "FN<TAB>input" lines, call the lib parser, print "FN<TAB>input<TAB>rc<TAB>value".
 * Build: cc [-fsanitize=...] -I$T/include -I$T/include/uapi dump.c $T/lib/libutil.a $T/lib/libnetlink.a -lmnl -lm
 */
#include <stdio.h>
#include <string.h>
#include <errno.h>
#include "utils.h"

#define SENTINEL 0x5a5a5a5aU

int main(void)
{
	char line[512];

	while (fgets(line, sizeof(line), stdin)) {
		char *in = strchr(line, '\t');
		unsigned int u = SENTINEL;
		__u64 v = 0;
		__s64 s = 0;
		int raw, rc;

		if (!in)
			continue;
		*in++ = 0;
		in[strcspn(in, "\n")] = 0;
		errno = 0;
		if (!strcmp(line, "RATE"))		{ rc = get_rate(&u, in); v = u; }
		else if (!strcmp(line, "RATE64"))	rc = get_rate64(&v, in);
		else if (!strcmp(line, "SIZE"))		{ rc = get_size(&u, in); v = u; }
		else if (!strcmp(line, "SIZE64"))	rc = get_size64(&v, in);
		else if (!strcmp(line, "TIME"))		{ rc = get_time(&u, in); v = u; }
		else if (!strcmp(line, "TIME64"))	{ rc = get_time64(&s, in); v = s; }
		else					{ rc = get_time_rtt(&u, in, &raw); v = u; }
		if (rc)
			printf("%s\t%s\trej\t%s\n", line, in,
			       !strcmp(line, "SIZE") && u != SENTINEL ? "CLOBBERED" : "-");
		else
			printf("%s\t%s\tacc\t%llu\n", line, in, (unsigned long long)v);
	}
	return 0;
}
