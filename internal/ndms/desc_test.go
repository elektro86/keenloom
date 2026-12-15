package ndms

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsOwnedDescription(t *testing.T) {
	owned := []string{
		"kl-tc // a", "kl-ts // a", "kl-hub // a", "kl-node // a",
		"kl // legacy", "kl-hub // legacy-spoke",
	}
	for _, d := range owned {
		if !IsOwnedDescription(d) {
			t.Errorf("%q must be owned", d)
		}
	}
	foreign := []string{"", "awg-manager", "kl-tc", "my kl // x", "kl-other // x", "klx // y"}
	for _, d := range foreign {
		if IsOwnedDescription(d) {
			t.Errorf("%q must be foreign", d)
		}
	}
	if got := Desc(DescTunClient, "x"); got != "kl-tc // x" {
		t.Errorf("Desc = %q", got)
	}
}

func TestForeignInterfaceIsNeverTouched(t *testing.T) {
	ifaces := map[string]map[string]any{
		"OpkgTun5":   {"description": "third-party vpn", "up": true},
		"OpkgTun6":   {"description": "kl // legacy", "up": true},
		"Wireguard5": {"description": "my wg", "up": true},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rci/show/interface/":
			_ = json.NewEncoder(w).Encode(ifaces)
		case r.Method == http.MethodPost && r.URL.Path == "/rci/":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if im, ok := body["interface"].(map[string]any); ok {
				for name, cfg := range im {
					c, _ := cfg.(map[string]any)
					if no, _ := c["no"].(bool); no {
						delete(ifaces, name)
					} else if up, ok := c["up"].(bool); ok {
						if cur, ok := ifaces[name]; ok {
							cur["up"] = up
						}
					} else {
						ifaces[name] = c
					}
				}
			}
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := NewOpkgTunManager(NewClient(ClientOptions{BaseURL: srv.URL + "/rci"}), nil)
	ctx := context.Background()

	if err := mgr.EnsureCreated(ctx, "OpkgTun5", "kl-tc // x"); !errors.Is(err, ErrForeignInterface) {
		t.Fatalf("EnsureCreated on foreign: got %v", err)
	}
	if err := mgr.EnsureUp(ctx, OpkgTunSpec{Name: "OpkgTun5", Description: "kl-tc // x", IP: "10.0.0.2", Mask: "255.255.255.255"}); !errors.Is(err, ErrForeignInterface) {
		t.Fatalf("EnsureUp on foreign: got %v", err)
	}
	if err := mgr.SetDown(ctx, "OpkgTun5"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SafeDelete(ctx, "OpkgTun5"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SafeDeleteWireGuard(ctx, "Wireguard5"); err != nil {
		t.Fatal(err)
	}
	if up, _ := ifaces["OpkgTun5"]["up"].(bool); !up {
		t.Fatal("foreign OpkgTun5 must stay up")
	}
	if ifaces["OpkgTun5"]["description"] != "third-party vpn" {
		t.Fatal("foreign description must not change")
	}
	if _, ok := ifaces["Wireguard5"]; !ok {
		t.Fatal("foreign Wireguard5 must not be deleted")
	}
	if foreign, err := mgr.IsForeignInterface(ctx, "OpkgTun5"); err != nil || !foreign {
		t.Fatalf("IsForeignInterface(OpkgTun5) = %v, %v", foreign, err)
	}

	// Интерфейс со старым префиксом — наш: удаляется.
	if err := mgr.SafeDelete(ctx, "OpkgTun6"); err != nil {
		t.Fatal(err)
	}
	if _, ok := ifaces["OpkgTun6"]; ok {
		t.Fatal("legacy-prefixed OpkgTun6 must be deleted")
	}
}
