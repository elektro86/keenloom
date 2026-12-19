package config

import (
	"os"
	"testing"
)

func TestWriteMeter(t *testing.T) {
	var m WriteMeter
	if meterFor("/opt/etc/test") != nil || !m.Start() {
		t.Fatal("unexpected active meter")
	}
	defer m.Stop()
	if meterFor("/var/run/keenloom/test") != nil || meterFor("/optional/test") != nil {
		t.Fatal("wrong root")
	}
	meterFor("/opt/etc/test").record(123, nil)
	meterFor("/opt/etc/test").record(40, os.ErrPermission)
	if got := m.Stats(); got.Writes != 1 || got.Errors != 1 || got.Bytes != 123 {
		t.Fatal(got)
	}
	m.Stop()
	if meterFor("/opt/etc/test") != nil {
		t.Fatal("still active")
	}
}
