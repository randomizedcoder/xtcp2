/* Table test for the unsigned parsers in lib/utils.c. HELPERS is the extracted source. */
#include <stdio.h>
#include HELPERS

enum fn { U, U64, U32, U16, U8 };
static const char *fname[] = { "get_unsigned", "get_u64", "get_u32", "get_u16", "get_u8" };

/* expected: "refused", or the value in decimal */
static const struct row {
	const char *description;
	enum fn fn;
	const char *arg;
	int base;
	const char *expected;
} rows[] = {
	{ "positive: u32 plain",                    U32, "5", 0, "5" },
	{ "positive: u32 hex",                      U32, "0x10", 0, "16" },
	{ "positive: u32 octal",                    U32, "010", 0, "8" },
	{ "positive: u32 plus sign",                U32, "+5", 0, "5" },
	{ "positive: u32 leading space",            U32, " 5", 0, "5" },
	{ "positive: u64 plain",                    U64, "5", 0, "5" },
	{ "positive: unsigned plain",               U,   "7", 0, "7" },
	{ "positive: u16 base 16 without prefix",   U16, "ff", 16, "255" },
	{ "boundary: u8 0",                         U8,  "0", 0, "0" },
	{ "boundary: u8 255",                       U8,  "255", 0, "255" },
	{ "boundary: u8 256",                       U8,  "256", 0, "refused" },
	{ "boundary: u16 65535",                    U16, "65535", 0, "65535" },
	{ "boundary: u16 65536",                    U16, "65536", 0, "refused" },
	{ "boundary: u32 4294967295",               U32, "4294967295", 0, "4294967295" },
	{ "boundary: u32 4294967296",               U32, "4294967296", 0, "refused" },
	{ "boundary: unsigned 4294967295",          U,   "4294967295", 0, "4294967295" },
	{ "boundary: unsigned 4294967296",          U,   "4294967296", 0, "refused" },
	{ "boundary: u64 2^64-1",                   U64, "18446744073709551615", 0, "18446744073709551615" },
	{ "boundary: u64 2^64",                     U64, "18446744073709551616", 0, "refused" },
	{ "negative: u8 -1",                        U8,  "-1", 0, "refused" },
	{ "negative: u16 -1",                       U16, "-1", 0, "refused" },
	{ "negative: u32 -1",                       U32, "-1", 0, "refused" },
	{ "negative: unsigned -1",                  U,   "-1", 0, "refused" },
	{ "negative: u64 -1",                       U64, "-1", 0, "refused" },
	{ "negative: u64 -5",                       U64, "-5", 0, "refused" },
	{ "negative: u32 -0",                       U32, "-0", 0, "refused" },
	{ "negative: u32 space then -1",            U32, " -1", 0, "refused" },
	{ "negative: u32 -0x1",                     U32, "-0x1", 0, "refused" },
	{ "negative: u8 -2^32+1",                   U8,  "-4294967295", 0, "refused" },
	{ "negative: u32 -2^32+5",                  U32, "-4294967291", 0, "refused" },
	{ "negative: u8 -2^64+1",                   U8,  "-18446744073709551615", 0, "refused" },
	{ "negative: u16 -2^64+1",                  U16, "-18446744073709551615", 0, "refused" },
	{ "negative: u32 -2^64+5",                  U32, "-18446744073709551611", 0, "refused" },
	{ "negative: unsigned -2^64+5",             U,   "-18446744073709551611", 0, "refused" },
	{ "negative: u64 -2^64+5",                  U64, "-18446744073709551611", 0, "refused" },
	{ "corner: empty",                          U32, "", 0, "refused" },
	{ "corner: lone minus",                     U32, "-", 0, "refused" },
	{ "corner: lone plus",                      U32, "+", 0, "refused" },
	{ "corner: letters",                        U32, "x", 0, "refused" },
	{ "corner: trailing letters",               U32, "5x", 0, "refused" },
	{ "corner: range form",                     U32, "1-5", 0, "refused" },
	{ "corner: minus after digits",             U32, "5-", 0, "refused" },
	{ "corner: plus then minus",                U32, "+-5", 0, "refused" },
};

int main(void)
{
	unsigned int i, fail = 0;

	for (i = 0; i < sizeof(rows) / sizeof(rows[0]); i++) {
		const struct row *r = &rows[i];
		unsigned long long v = 0;
		char got[32];
		int rc;

		errno = 0;
		switch (r->fn) {
		case U:   { unsigned int x = 0; rc = get_unsigned(&x, r->arg, r->base); v = x; break; }
		case U64: { __u64 x = 0; rc = get_u64(&x, r->arg, r->base); v = x; break; }
		case U32: { __u32 x = 0; rc = get_u32(&x, r->arg, r->base); v = x; break; }
		case U16: { __u16 x = 0; rc = get_u16(&x, r->arg, r->base); v = x; break; }
		default:  { __u8 x = 0; rc = get_u8(&x, r->arg, r->base); v = x; break; }
		}
		if (rc)
			snprintf(got, sizeof(got), "refused");
		else
			snprintf(got, sizeof(got), "%llu", v);
		if (strcmp(got, r->expected)) {
			fail++;
			printf("FAIL %-40s %s(\"%s\", %d): got %s, expected %s\n",
			       r->description, fname[r->fn], r->arg, r->base, got, r->expected);
		}
	}
	printf("%u rows, %u failed (%zu-bit long)\n", i, fail, sizeof(long) * 8);
	return fail != 0;
}
