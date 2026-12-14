//go:build !linux && !darwin && !freebsd

package backup

func availableDiskBytes(_ string) (uint64, bool) {
	return 0, false
}
