/* compare the stock and patched idle damping table over a grid; report where they differ */
#include <stdio.h>
#include <string.h>
#include <linux/types.h>
#include <math.h>
unsigned int tc_calc_xmittime(__u64 rate, __u64 size);
#include "old.inc"
#include "new.inc"
static double tick = 15.625;
unsigned int tc_calc_xmittime(__u64 rate, __u64 size)
{ double v = __builtin_ceil(tick * 1000000 * ((double)size / (double)rate)); return v > 4294967295u ? 4294967295u : v; }
int main(void)
{
	static const unsigned bps[] = {1, 12, 125, 1250, 125000, 1250000, 12500000, 1250000000, 4294967295u};
	static const unsigned av[] = {1, 64, 1000, 1500, 9000, 65536};
	int n = 0, same = 0, diff_lo = 0, diff_hi = 0;
	for (int w = 1; w < 31; w++) for (unsigned b = 0; b < 9; b++) for (unsigned a = 0; a < 6; a++) {
		__u8 o[256], p[256];
		int co = OLD(w, av[a], bps[b], o), cn = NEW(w, av[a], bps[b], p);
		n++;
		if (co == cn && (co < 0 || !memcmp(o, p, 256))) same++;
		else if (co < 24) { diff_lo++; printf("DIFF clog %d/%d Wlog %d bps %u avpkt %u\n", co, cn, w, bps[b], av[a]); }
		else diff_hi++;
	}
	printf("cases %d, identical %d, differ with clog < 24: %d, differ with clog >= 24: %d\n", n, same, diff_lo, diff_hi);
	return diff_lo != 0;
}
