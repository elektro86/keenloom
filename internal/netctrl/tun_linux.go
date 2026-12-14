//go:build linux

package netctrl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	iffTun  = 0x0001
	iffNoPI = 0x1000
)

type ifReq struct {
	Name  [16]byte
	Flags uint16
	_     [22]byte
}

// OpenTUN открывает существующий (или создаёт новый) TUN-интерфейс через /dev/net/tun.
func OpenTUN(ifaceName string) (*os.File, error) {
	if len(ifaceName) == 0 || len(ifaceName) >= 16 {
		return nil, fmt.Errorf("invalid tun iface name %q", ifaceName)
	}
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}
	var req ifReq
	copy(req.Name[:], ifaceName)
	req.Flags = iffTun | iffNoPI

	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TUNSETIFF), uintptr(unsafe.Pointer(&req)))
	if errno != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("ioctl TUNSETIFF %s: %w", ifaceName, errno)
	}
	return f, nil
}

// HeldTUNInterfaces возвращает множество имён TUN-интерфейсов, удерживаемых другими процессами.
// Обходит /proc через os.ReadDir без сортировки glob и пропускает собственный PID до чтения fd/.
func HeldTUNInterfaces() map[string]bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	myPID := strconv.Itoa(os.Getpid())
	held := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid := entry.Name()
		if pid == myPID || !isAllDigits(pid) {
			continue
		}
		fdDir := filepath.Join("/proc", pid, "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil || target != "/dev/net/tun" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join("/proc", pid, "fdinfo", fd.Name()))
			if err != nil {
				continue
			}
			if name := parseFDInfoIface(raw); name != "" {
				held[name] = true
			}
		}
	}
	return held
}

// IsTUNHeld проверяет через /proc/*/fdinfo/*, занят ли указанный TUN-интерфейс другим процессом.
func IsTUNHeld(ifaceName string) bool {
	if ifaceName == "" {
		return false
	}
	return HeldTUNInterfaces()[ifaceName]
}

// parseFDInfoIface извлекает точное имя интерфейса из строки "iff:\t<name>" в /proc/<pid>/fdinfo/<fd>.
func parseFDInfoIface(raw []byte) string {
	const prefix = "iff:\t"
	for len(raw) > 0 {
		var line []byte
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 {
			line = raw[:idx]
			raw = raw[idx+1:]
		} else {
			line = raw
			raw = nil
		}
		if bytes.HasPrefix(line, []byte(prefix)) {
			return string(bytes.TrimSpace(line[len(prefix):]))
		}
	}
	return ""
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
