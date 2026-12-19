package sysmon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChildWrites(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "7"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "7", "io"), []byte("wchar: 9000\nwrite_bytes: 4096\ncancelled_write_bytes: 123\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cur := readChildWrites(dir, map[int]ProcessRef{7: {}, 8: {}})
	if len(cur) != 1 || cur[7] != 4096 {
		t.Fatal(cur)
	}
	p := ProcessStats{PID: 7}
	p.addWrites(nil, cur)
	p.addWrites(cur, nil)
	p.addWrites(cur, map[int]uint64{7: 0})
	p.addWrites(cur, cur)
	p.addWrites(map[int]uint64{7: 1024}, cur)
	if p.IOIntervals != 2 || p.WriteBytes != 3072 {
		t.Fatal(p)
	}
	_, _, _, _, started, ok := parsePIDStat("7 (test) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 1234")
	if !ok || started != 1234 {
		t.Fatal(started)
	}
}
