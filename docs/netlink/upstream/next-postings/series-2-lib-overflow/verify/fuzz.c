/* fuzz.c: libFuzzer harness, feeds one string to the seven lib parsers.
 * Build lib/ with clang -fsanitize=fuzzer-no-link,address,undefined,float-cast-overflow
 * -fno-sanitize-recover=undefined, then link this with -fsanitize=fuzzer,address,undefined.
 * Besides the sanitizers it checks that get_size() leaves its output alone on failure.
 */
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include "utils.h"

int LLVMFuzzerTestOneInput(const uint8_t *data, size_t len)
{
	char s[128];
	unsigned int u = 0x5a5a5a5a;
	__u64 v;
	__s64 t;
	int raw;

	if (len >= sizeof(s))
		return 0;
	memcpy(s, data, len);
	s[len] = 0;

	get_rate(&u, s);
	get_rate64(&v, s);
	get_size64(&v, s);
	get_time(&u, s);
	get_time64(&t, s);
	get_time_rtt(&u, s, &raw);
	u = 0x5a5a5a5a;
	if (get_size(&u, s) && u != 0x5a5a5a5a)
		abort();
	return 0;
}
