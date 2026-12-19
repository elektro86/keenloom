package config

import (
	"os"
	"runtime"
	"testing"
	"time"
)

func TestAtomicIfChanged(t *testing.T) {
	path := t.TempDir() + "/settings"
	save := func(body string) os.FileInfo {
		t.Helper()
		if err := WriteFileAtomicIfChanged(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	save("abc")
	old := time.Unix(1600000000, 0)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if !save("abc").ModTime().Equal(old) {
		t.Fatal("rewrote unchanged data")
	}
	save("xyz")
	if data, err := os.ReadFile(path); err != nil || string(data) != "xyz" {
		t.Fatal("same-size update lost", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if save("xyz").Mode().Perm() != 0600 {
			t.Fatal("wrong permissions")
		}
	}
	if err := WriteFileAtomicIfChanged(path+"/bad", nil, 0600); err == nil {
		t.Fatal("missing error")
	}
}
