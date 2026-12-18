package netctrl

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/exitreg"
)

func TestUpdateTransportDoesNotFallBackWhenExitIsUnavailable(t *testing.T) {
	settings, err := config.NewSettingsStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := server.Client()
	client.Transport = UpdateTransport{Settings: settings, Exits: exitreg.NewRegistry(nil)}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("system connection: status = %d", resp.StatusCode)
	}

	if _, err := settings.Update(func(s *config.Settings) {
		s.UpdateConnection = "exit:unavailable-client"
	}); err != nil {
		t.Fatal(err)
	}
	if resp, err := client.Get(server.URL); err == nil {
		resp.Body.Close()
		t.Fatal("expected unavailable exit to fail")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("server received %d requests, expected only the system request", got)
	}
}
