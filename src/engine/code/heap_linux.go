//go:build cgo

package code

/*
#include <malloc.h>

static void keep_heaps_small(void) {
#ifdef __GLIBC__
	mallopt(M_TOP_PAD, 4096);
#endif
}
*/
import "C"

import "sync"

var keepHeapsSmall = sync.OnceFunc(func() { C.keep_heaps_small() })
