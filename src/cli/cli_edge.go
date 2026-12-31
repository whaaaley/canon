package cli

import "os"

func sameOnDisk(a, b string) bool {
	first, errA := os.Lstat(a)
	second, errB := os.Lstat(b)
	return errA == nil && errB == nil && os.SameFile(first, second)
}
