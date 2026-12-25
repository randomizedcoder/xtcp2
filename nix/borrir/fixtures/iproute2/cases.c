/* One function per row of expected.json. The pairs exercised are borrIR's
 * built-in C pairs (malloc/calloc/strdup/realloc/free) plus the FILE* pair
 * from rules/iproute2.json (borrIR already knows fclose as a deallocator).
 * Every function that produces a finding must have a row; functions that
 * produce none must not be reported either (selftest.py fails on extras). */
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct holder { void *p; };

int *malloc_read_after_free(void) { int *p = malloc(4); free(p); return p; }
void malloc_double_free(void) { int *p = malloc(4); free(p); free(p); }
int calloc_leak_on_error(int bad) { int *p = calloc(1, 4); if (bad) return 1; free(p); return 0; }
void strdup_then_free(const char *s) { char *d = strdup(s); free(d); }
char *strdup_null_guard(const char *s) { char *d = strdup(s); if (!d) return NULL; free(d); return NULL; }
int realloc_old_read(void) { int *p = malloc(4); int *q = realloc(p, 8); int r = *p; free(q); return r; }
void handoff_into_caller(struct holder *h) { h->p = malloc(4); }
void printed_leak(const char *s) { char *d = strdup(s); printf("%s\n", d); }
char *stack_escape(void) { char b[8]; b[0] = 0; return b; }

int stream_safe(int bad) { char *buf; size_t len; FILE *f = open_memstream(&buf, &len); if (!f) return 1; if (bad) { fclose(f); free(buf); return 1; } fclose(f); free(buf); return 0; }
int stream_leak(int bad) { char *buf; size_t len; FILE *f = open_memstream(&buf, &len); if (bad) return 1; fclose(f); free(buf); return 0; }
void stream_close_twice(void) { char *buf; size_t len; FILE *f = open_memstream(&buf, &len); fclose(f); fclose(f); free(buf); }
