//go:build unix

package testtree

func symlinkPrivilegeMissing(error) bool {
	return false
}
