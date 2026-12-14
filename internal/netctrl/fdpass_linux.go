//go:build linux

package netctrl

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const (
	fdPassPollInterval = 100 * time.Millisecond
	fdPassWriteTimeout = 2 * time.Second
	fdPassMaxWait      = 60 * time.Second
)

// FDPassServer подключается к Unix-сокету (-tun-fd-sock), который слушает
// движок (qwdtt-client / mrtt-client в recvTunFD), и передаёт ему открытый
// дескриптор TUN через SCM_RIGHTS.
type FDPassServer struct {
	sockPath  string
	tunFile   *os.File
	stopCh    chan struct{}
	stopOnce  sync.Once
	closeOnce sync.Once
	done      chan struct{}
}

func StartFDPassServer(sockPath string, tunFile *os.File) (*FDPassServer, error) {
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, err
	}
	// Удаляем возможный осиротевший сокет от прошлого запуска, чтобы
	// net.ListenUnix в движке не падал с "bind: address already in use".
	_ = os.Remove(sockPath)

	addr, err := net.ResolveUnixAddr("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("resolve unix %s: %w", sockPath, err)
	}

	s := &FDPassServer{
		sockPath: sockPath,
		tunFile:  tunFile,
		stopCh:   make(chan struct{}),
		done:     make(chan struct{}),
	}
	go s.deliver(addr)
	return s, nil
}

func (s *FDPassServer) deliver(addr *net.UnixAddr) {
	defer close(s.done)
	// Вызов tunFile.Fd() переводит дескриптор в blocking-режим — это безопасно,
	// так как демон сам не читает/не пишет tunFile, а лишь передаёт его через SCM_RIGHTS.
	rights := syscall.UnixRights(int(s.tunFile.Fd()))
	ticker := time.NewTicker(fdPassPollInterval)
	defer ticker.Stop()
	deadline := time.NewTimer(fdPassMaxWait)
	defer deadline.Stop()

	for {
		if s.trySend(addr, rights) {
			return
		}
		select {
		case <-s.stopCh:
			return
		case <-deadline.C:
			return
		case <-ticker.C:
		}
	}
}

func (s *FDPassServer) trySend(addr *net.UnixAddr, rights []byte) bool {
	conn, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(fdPassWriteTimeout))
	_, _, err = conn.WriteMsgUnix([]byte{1}, rights, nil)
	return err == nil
}

// Close останавливает доставку FD, удаляет Unix-сокет и закрывает TUN-дескриптор (безопасно при повторных вызовах).
func (s *FDPassServer) Close() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	<-s.done
	s.closeOnce.Do(func() {
		_ = os.Remove(s.sockPath)
		if s.tunFile != nil {
			_ = s.tunFile.Close()
		}
	})
}
