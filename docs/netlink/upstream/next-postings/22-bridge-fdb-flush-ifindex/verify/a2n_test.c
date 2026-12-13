/* Table test of ll_idx_a2n(). Build: gcc -DFN='"a2n.h"' a2n_test.c (a2n.h from a2n_extract.py). */
#include <errno.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include FN

static const struct {
	const char *description;
	const char *name;
	unsigned int expected;
} rows[] = {
	{ "positive: if5",                          "if5", 5 },
	{ "positive: if1, smallest",                "if1", 1 },
	{ "positive: leading zeros",                "if005", 5 },
	{ "boundary: INT_MAX, largest ifindex",     "if2147483647", 2147483647 },
	{ "boundary: INT_MAX + 1",                  "if2147483648", 0 },
	{ "boundary: UINT_MAX",                     "if4294967295", 0 },
	{ "boundary: UINT_MAX + 1",                 "if4294967296", 0 },
	{ "boundary: 2^32 + 5 wraps to 5",          "if4294967301", 0 },
	{ "boundary: 2^64 + 5",                     "if18446744073709551621", 0 },
	{ "boundary: 20 nines",                     "if99999999999999999999", 0 },
	{ "boundary: if0 is not an ifindex",        "if0", 0 },
	{ "negative: minus sign",                   "if-1", 0 },
	{ "negative: minus, wraps to 5 on 64-bit",  "if-4294967291", 0 },
	{ "negative: minus, wraps to 5 from 2^64",  "if-18446744073709551611", 0 },
	{ "negative: plus sign",                    "if+5", 0 },
	{ "negative: space before the number",      "if 5", 0 },
	{ "negative: tab before the number",        "if\t5", 0 },
	{ "negative: letter after the number",      "if5x", 0 },
	{ "negative: fraction",                     "if5.9", 0 },
	{ "negative: space after the number",       "if5 ", 0 },
	{ "negative: hex",                          "if0x5", 0 },
	{ "negative: no number",                    "if", 0 },
	{ "negative: not a number",                 "ifx", 0 },
	{ "negative: empty name",                   "", 0 },
	{ "negative: one letter",                   "i", 0 },
	{ "negative: other prefix",                 "eth5", 0 },
	{ "negative: upper case prefix",            "IF5", 0 },
	{ "negative: number only",                  "5", 0 },
	{ "corner: errno left set by an earlier call", "if7", 7 },
};

int main(void)
{
	unsigned int i, got, bad = 0;

	for (i = 0; i < sizeof(rows) / sizeof(rows[0]); i++) {
		errno = i == sizeof(rows) / sizeof(rows[0]) - 1 ? ERANGE : 0;
		got = ll_idx_a2n(rows[i].name);
		if (got != rows[i].expected)
			bad++;
		printf("%s %-44s [%s] expected %u got %u\n", got == rows[i].expected ? "ok  " : "FAIL",
		       rows[i].description, rows[i].name, rows[i].expected, got);
	}
	printf("%u failed\n", bad);
	return bad;
}
