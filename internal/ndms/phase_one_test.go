package ndms

import (
	"testing"
	"time"
)

func TestSpoolBackoff(t *testing.T) {
	d := 500 * time.Millisecond
	for _, want := range []time.Duration{1, 2, 4, 5, 5} {
		d = nextSpoolDelay(d, false)
		if d != want*time.Second {
			t.Fatal(d)
		}
	}
	if nextSpoolDelay(d, true) != 500*time.Millisecond {
		t.Fatal("slow after activity")
	}
}

func BenchmarkPhaseOneInstall(b *testing.B) {
	old := hookDirs
	defer func() { hookDirs = old }()
	hookDirs = []string{b.TempDir()}
	for b.Loop() {
		if err := InstallHooks("/var/run/keenloom/hooks/ndm-hooks"); err != nil {
			b.Fatal(err)
		}
	}
}
