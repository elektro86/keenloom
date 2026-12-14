//go:build !linux

package netctrl

import (
	"errors"
	"os"
)

func OpenTUN(_ string) (*os.File, error) {
	return nil, errors.New("TUN interfaces are only supported on Linux")
}

func IsTUNHeld(_ string) bool {
	return false
}

// HeldTUNInterfaces возвращает множество TUN-интерфейсов, удерживаемых другими процессами (только Linux).
func HeldTUNInterfaces() map[string]bool {
	return nil
}
