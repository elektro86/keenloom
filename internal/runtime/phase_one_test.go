package runtime

import (
	"bytes"
	"os"
	"testing"
)

func TestTrimRetainsCompleteLines(t *testing.T) {
	l := NewRingLog(t.TempDir()+"/log", 20, nil)
	if _, err := l.Write([]byte("previous line\npartial\nend\n")); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if data, err := os.ReadFile(l.path); err != nil || string(data) != "end\n" || l.size != 4 {
		t.Fatalf("tail %q size %d err %v", data, l.size, err)
	}
	l.Write([]byte("next\n"))
	if data, err := os.ReadFile(l.path); err != nil || string(data) != "end\nnext\n" {
		t.Fatalf("append %q %v", data, err)
	}
}

func BenchmarkPhaseOneTrim(b *testing.B) {
	l := NewRingLog(b.TempDir()+"/log", DefaultRingLogCap, nil)
	data := bytes.Repeat([]byte("line\n"), 105000)
	for b.Loop() {
		if err := os.WriteFile(l.path, data, 0600); err != nil {
			b.Fatal(err)
		}
		l.trimLocked()
	}
}
