package awgmanager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nikpsov/keenloom/internal/updateproxy"
)

func TestSubscriptionResolution(t *testing.T) {
	p := Provider{Path: filepath.Join(t.TempDir(), "subscriptions.json")}
	r := updateproxy.Registry{p}
	const ref = "awgm:abc"
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(p.Path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`[{"id":"abc","label":"Finland","listenPort":11006,"enabled":true,"url":"private"}]`)
	list, err := p.List()
	if err != nil || len(list) != 1 || list[0].Label != "Finland" || !list[0].Available {
		t.Fatal(list, err)
	}
	for _, port := range []string{"11006", "11008"} {
		write(`[{"id":"abc","label":"Finland","listenPort":` + port + `,"enabled":true}]`)
		u, err := r.Resolve(ref)
		if err != nil || u.String() != "socks5://127.0.0.1:"+port {
			t.Fatal(u, err)
		}
	}
	for _, data := range []string{`[]`, `[{"id":"abc","enabled":false,"listenPort":11006}]`, `[{"id":"abc","enabled":true}]`, `broken`} {
		write(data)
		if _, err := r.Resolve(ref); err == nil {
			t.Fatal(data)
		}
	}
}
