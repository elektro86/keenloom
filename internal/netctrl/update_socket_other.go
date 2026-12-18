//go:build !linux

package netctrl

import (
	"errors"
	"syscall"
)

func bindUpdateSocket(string) func(string, string, syscall.RawConn) error {
	return func(string, string, syscall.RawConn) error {
		return errors.New("привязка сокета к интерфейсу доступна только на Linux")
	}
}
