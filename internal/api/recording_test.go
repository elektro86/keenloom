package api

import (
	"github.com/nikpsov/keenloom/internal/config"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecordingAPI(t *testing.T) {
	st, err := config.NewSettingsStore(t.TempDir() + "/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, dev := range []bool{false, true} {
		srv := NewServer(ServerConfig{Settings: st, DevNoAuth: dev})
		defer srv.Close()
		call := func(method, path string, status int, contains string) {
			t.Helper()
			req := httptest.NewRequest(method, "/api/system/recording"+path, nil)
			req.Header.Set("X-Requested-With", "keenloom")
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != status || !strings.Contains(w.Body.String(), contains) {
				t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
			}
			if dev && w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cacheable")
			}
			if status == 200 && path == "/report" && w.Header().Get("Content-Disposition") == "" {
				t.Fatal("not attachment")
			}
		}
		if !dev {
			call("GET", "/report", 401, "")
			call("POST", "/start", 401, "")
			continue
		}
		call("GET", "", 200, `"active":false`)
		call("GET", "/report", 404, "")
		call("POST", "/start", 200, `"active":true`)
		call("POST", "/clear", 409, "")
		call("POST", "/stop", 200, `"active":false`)
		call("GET", "/report", 200, "heapBytes")
		call("POST", "/clear", 200, `"started":0`)
	}
}
