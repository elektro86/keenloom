package instances

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nikpsov/keenloom/internal/engines"
)

func TestBuildServerPresence(t *testing.T) {
	users := []engines.ServerUser{
		{ID: "u1", Name: "Alice", Password: "pw1", Enabled: true},
		{ID: "u2", Name: "Bob", Password: "pw2", Enabled: true},
		{ID: "u3", Name: "Disabled", Password: "pw3", Enabled: false},
	}
	entries := []adminPasswordEntry{
		{Password: "pw1", ActiveDevices: 2, DownBytes: 1048576, UpBytes: 262144},
		{Password: "pw2", ActiveDevices: 0, DownBytes: 512, UpBytes: 128},
		{Password: "pw3", ActiveDevices: 1, DownBytes: 100, UpBytes: 50},
	}

	got := buildServerPresence(users, entries)
	if !got.Supported || got.OnlineUsers != 1 {
		t.Fatalf("unexpected header: supported=%v onlineUsers=%d", got.Supported, got.OnlineUsers)
	}
	if u1 := got.Users["u1"]; !u1.Online || u1.ActiveDevices != 2 || u1.DownBytes != 1048576 || u1.UpBytes != 262144 {
		t.Fatalf("u1 mismatch: %+v", u1)
	}
	if u2 := got.Users["u2"]; u2.Online || u2.ActiveDevices != 0 || u2.DownBytes != 512 {
		t.Fatalf("u2 mismatch: %+v", u2)
	}
	// Отключённый пользователь не должен считаться онлайн.
	if u3 := got.Users["u3"]; u3.Online {
		t.Fatalf("disabled user must not be online: %+v", u3)
	}
}

func TestFetchAdminPasswords(t *testing.T) {
	const wantTok = "secret-admin-tok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/passwords" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+wantTok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(adminPasswordsResp{
			Passwords: []adminPasswordEntry{
				{Password: "pw1", ActiveDevices: 1, DownBytes: 2048, UpBytes: 1024},
			},
		})
	}))
	defer srv.Close()

	entries, err := fetchAdminPasswords(context.Background(), srv.Client(), srv.URL+"/admin/passwords", wantTok)
	if err != nil {
		t.Fatalf("fetchAdminPasswords: %v", err)
	}
	if len(entries) != 1 || entries[0].Password != "pw1" || entries[0].ActiveDevices != 1 {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	if _, err := fetchAdminPasswords(context.Background(), srv.Client(), srv.URL+"/admin/passwords", "wrong"); err == nil {
		t.Fatalf("expected error on unauthorized token")
	}
}
