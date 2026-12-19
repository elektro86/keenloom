package runtime

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const DefaultRingLogCap = 512 * 1024

// RingLog хранит ограниченный лог процесса в tmpfs (<= 512 КБ) и отдаёт хвост строк.
type RingLog struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	onLine   func(ts, line string)
	f        *os.File
	size     int64
}

func NewRingLog(path string, maxBytes int64, onLine func(ts, line string)) *RingLog {
	if maxBytes <= 0 {
		maxBytes = DefaultRingLogCap
	}
	return &RingLog{
		path:     path,
		maxBytes: maxBytes,
		onLine:   onLine,
	}
}

func (l *RingLog) ensureOpenLocked() error {
	if l.f != nil {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(l.path), 0o700)
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if info, err := f.Stat(); err == nil {
		l.size = info.Size()
	} else {
		l.size = 0
	}
	l.f = f
	return nil
}

func (l *RingLog) Path() string { return l.path }

// Write реализует io.Writer (удобно для log.SetOutput(io.MultiWriter(os.Stderr, ringLog))).
// Строки пишутся как есть без дублирования префикса времени.
func (l *RingLog) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	l.mu.Lock()
	if err := l.ensureOpenLocked(); err == nil {
		n, werr := l.f.Write(p)
		if werr != nil {
			_ = l.f.Close()
			l.f = nil
		} else {
			l.size += int64(n)
			if l.size > l.maxBytes {
				l.trimLocked()
			}
		}
	}
	l.mu.Unlock()
	return len(p), nil
}

func (l *RingLog) Append(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	ts := time.Now().Format("15:04:05")
	formatted := ts + " " + line + "\n"

	l.mu.Lock()
	if err := l.ensureOpenLocked(); err == nil {
		n, werr := l.f.WriteString(formatted)
		if werr != nil {
			_ = l.f.Close()
			l.f = nil
		} else {
			l.size += int64(n)
			if l.size > l.maxBytes {
				l.trimLocked()
			}
		}
	}
	cb := l.onLine
	l.mu.Unlock()

	if cb != nil {
		cb(ts, line)
	}
}

// Clear keeps the append descriptor valid for the running process.
func (l *RingLog) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	err := os.Truncate(l.path, 0)
	if os.IsNotExist(err) {
		err = nil
	}
	if err == nil {
		l.size = 0
	}
	return err
}

func (l *RingLog) trimLocked() {
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
	f, err := os.Open(l.path)
	if err != nil {
		return
	}
	size, err := f.Seek(0, io.SeekEnd)
	keep := l.maxBytes / 2
	if err != nil || size <= keep {
		_ = f.Close()
		if err == nil {
			l.size = size
		}
		return
	}
	tail := make([]byte, keep)
	_, err = f.ReadAt(tail, size-keep)
	_ = f.Close()
	if err != nil {
		return
	}
	if idx := bytes.IndexByte(tail, '\n'); idx >= 0 && idx+1 < len(tail) {
		tail = tail[idx+1:]
	}
	if err := os.WriteFile(l.path, tail, 0o600); err == nil {
		l.size = int64(len(tail))
	}
}

func (l *RingLog) Close() {
	l.mu.Lock()
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
	l.mu.Unlock()
}

// Tail возвращает последние n строк лога (если n <= 0 — все строки).
// При небольшом n читает с конца файла окном, избегая загрузки всего 512 КБ буфера в память.
func (l *RingLog) Tail(n int) []string {
	l.mu.Lock()
	raw, err := readFileTail(l.path, n)
	l.mu.Unlock()
	if err != nil || len(raw) == 0 {
		return nil
	}
	trimmed := bytes.TrimRight(raw, "\n")
	if len(trimmed) == 0 {
		return nil
	}
	lines := strings.Split(string(trimmed), "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func readFileTail(path string, n int) ([]byte, error) {
	if n <= 0 {
		return os.ReadFile(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size == 0 {
		return nil, nil
	}
	window := int64(32 * 1024)
	if est := int64(n) * 512; est > window {
		window = est
	}
	for {
		if window >= size {
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			return io.ReadAll(f)
		}
		if _, err := f.Seek(size-window, io.SeekStart); err != nil {
			return nil, err
		}
		buf, err := io.ReadAll(f)
		if err != nil {
			return nil, err
		}
		if bytes.Count(buf, []byte{'\n'}) >= n+1 {
			if idx := bytes.IndexByte(buf, '\n'); idx >= 0 && idx+1 < len(buf) {
				buf = buf[idx+1:]
			}
			return buf, nil
		}
		window *= 2
	}
}
