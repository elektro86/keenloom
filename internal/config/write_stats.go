package config

import (
	"strings"
	"sync/atomic"
)

// WriteStats counts logical operations, never paths, payloads or tmpfs writes.
type WriteStats struct {
	Writes  uint64 `json:"writes"`
	Skipped uint64 `json:"skipped"`
	Bytes   uint64 `json:"bytes"`
	Errors  uint64 `json:"errors"`
}

type WriteMeter struct {
	writes, skipped, bytes, errors atomic.Uint64
}

var activeMeter atomic.Pointer[WriteMeter]

func (m *WriteMeter) Start() bool { return activeMeter.CompareAndSwap(nil, m) }
func (m *WriteMeter) Stop()       { activeMeter.CompareAndSwap(m, nil) }
func (m *WriteMeter) Stats() WriteStats {
	return WriteStats{Writes: m.writes.Load(), Skipped: m.skipped.Load(), Bytes: m.bytes.Load(), Errors: m.errors.Load()}
}

func meterFor(path string) *WriteMeter {
	if m := activeMeter.Load(); m != nil && strings.HasPrefix(path, "/opt/") {
		return m
	}
	return nil
}
func (m *WriteMeter) record(n int, err error) {
	if err != nil {
		m.errors.Add(1)
		return
	}
	m.bytes.Add(uint64(n))
	m.writes.Add(1)
}
