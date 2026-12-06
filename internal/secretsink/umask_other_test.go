//go:build !unix

package secretsink_test

func unixUmask(mask int) int {
	_ = mask
	return 0
}
