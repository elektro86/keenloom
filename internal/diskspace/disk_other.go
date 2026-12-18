//go:build !linux && !darwin && !freebsd

package diskspace

func Available(_ string) (uint64, bool) {
	return 0, false
}
