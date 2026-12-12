/* Boundary checks for the lib parsers. Build against an iproute2 tree:
 *   gcc -fsanitize=undefined,float-cast-overflow -I$T/include -I$T/include/uapi \
 *       boundary-test.c $T/lib/libutil.a $T/lib/libnetlink.a -lmnl -lm
 * Exit status is the number of failed rows.
 */
#include <stdio.h>
#include <string.h>
#include <limits.h>
#include "utils.h"

#define SENTINEL 0x5a5a5a5aU

enum fn { RATE, RATE64, SIZE, SIZE64, TIME, TIME64, RTT };

static const struct row {
	const char *description;
	enum fn fn;
	const char *in;
	int expected_rc;		/* 0 accept, -1 reject */
	unsigned long long expected;	/* value on accept; on reject SIZE must keep SENTINEL */
} rows[] = {
	{ "rate: ordinary",			RATE,   "8000bit",		 0, 1000 },
	{ "rate: UINT_MAX bytes/s",		RATE,   "34359738360bit",	 0, UINT_MAX },
	{ "rate: UINT_MAX + .5 truncates",	RATE,   "34359738364bit",	 0, UINT_MAX },
	{ "rate: 2^32 bytes/s",		RATE,   "34359738368bit",	-1, 0 },
	{ "rate: huge",			RATE,   "1e30",			-1, 0 },
	{ "rate: nan",				RATE,   "nan",			-1, 0 },
	{ "rate: negative",			RATE,   "-1",			-1, 0 },
	{ "rate64: ordinary",			RATE64, "100gbit",		 0, 12500000000ULL },
	{ "rate64: largest double below 2^64",	RATE64, "147573952589676396544bit", 0, 18446744073709549568ULL },
	{ "rate64: 2^64 bytes/s",		RATE64, "147573952589676412928bit", -1, 0 },
	{ "rate64: inf",			RATE64, "infbit",		-1, 0 },
	{ "rate64: nan",			RATE64, "nan",			-1, 0 },
	{ "size64: ordinary",			SIZE64, "10k",			 0, 10240 },
	{ "size64: largest double below 2^64",	SIZE64, "18446744073709549568",	 0, 18446744073709549568ULL },
	{ "size64: 2^64",			SIZE64, "18446744073709551616",	-1, 0 },
	{ "size64: nan",			SIZE64, "nan",			-1, 0 },
	{ "size64: inf",			SIZE64, "inf",			-1, 0 },
	{ "size: UINT_MAX",			SIZE,   "4294967295",		 0, UINT_MAX },
	{ "size: 2^32, output untouched",	SIZE,   "4294967296",		-1, SENTINEL },
	{ "size: 1e30, output untouched",	SIZE,   "1e30",			-1, SENTINEL },
	{ "size: nan, output untouched",	SIZE,   "nan",			-1, SENTINEL },
	{ "size: empty, output untouched",	SIZE,   "",			-1, SENTINEL },
	{ "time: ordinary",			TIME,   "5ms",			 0, 5000 },
	{ "time: UINT_MAX us",			TIME,   "4294967295us",		 0, UINT_MAX },
	{ "time: UINT_MAX + .5 truncates",	TIME,   "4294967295.5us",	 0, UINT_MAX },
	{ "time: 2^32 us",			TIME,   "4294967296us",		-1, 0 },
	{ "time: 5000s",			TIME,   "5000s",		-1, 0 },
	{ "time: nan",				TIME,   "nan",			-1, 0 },
	{ "time64: ordinary",			TIME64, "1s",			 0, 1000000000ULL },
	{ "time64: largest double below 2^63",	TIME64, "9223372036854774784ns", 0, 9223372036854774784ULL },
	{ "time64: 2^63 ns",			TIME64, "9223372036854775808ns", -1, 0 },
	{ "time64: nan",			TIME64, "nan",			-1, 0 },
	{ "rtt: ordinary",			RTT,    "300ms",		 0, 300 },
	{ "rtt: fraction rounds up",		RTT,    "1.5ms",		 0, 2 },
	{ "rtt: UINT_MAX raw",			RTT,    "4294967295",		 0, UINT_MAX },
	{ "rtt: UINT_MAX + .5",		RTT,    "4294967295.5ms",	-1, 0 },
	{ "rtt: 5000000s",			RTT,    "5000000s",		-1, 0 },
	{ "rtt: nan (no dot, strtoul)",		RTT,    "nan",			-1, 0 },
	{ "rtt: nan. (dot is left over)",	RTT,    "nan.",			-1, 0 },
	{ "rtt: nan.5ms",			RTT,    "nan.5ms",		-1, 0 },
};

int main(void)
{
	int failed = 0;
	size_t i;

	for (i = 0; i < sizeof(rows) / sizeof(rows[0]); i++) {
		const struct row *r = &rows[i];
		unsigned int u = SENTINEL;
		__u64 v = 0;
		__s64 s = 0;
		int raw, rc, ok;

		switch (r->fn) {
		case RATE:   rc = get_rate(&u, r->in); v = u; break;
		case RATE64: rc = get_rate64(&v, r->in); break;
		case SIZE:   rc = get_size(&u, r->in); v = u; break;
		case SIZE64: rc = get_size64(&v, r->in); break;
		case TIME:   rc = get_time(&u, r->in); v = u; break;
		case TIME64: rc = get_time64(&s, r->in); v = s; break;
		default:     rc = get_time_rtt(&u, r->in, &raw); v = u; break;
		}
		rc = rc ? -1 : 0;
		ok = rc == r->expected_rc &&
		     (rc ? (r->fn != SIZE || v == r->expected) : v == r->expected);
		if (!ok)
			failed++;
		printf("%-4s %-38s %-26s rc=%2d", ok ? "ok" : "FAIL", r->description, r->in, rc);
		if (!rc || r->fn == SIZE)
			printf(" value=%llu", (unsigned long long)v);
		printf("\n");
	}
	printf("%d failed of %zu\n", failed, sizeof(rows) / sizeof(rows[0]));
	return failed;
}
