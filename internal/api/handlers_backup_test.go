package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/nikpsov/keenloom/internal/backup"
	"github.com/nikpsov/keenloom/internal/config"
)

func TestBackupHTTPHandlersEndToEnd(t *testing.T) {
	root := t.TempDir()
	paths := config.Paths{
		DataDir: filepath.Join(root, "etc"),
		RunDir:  filepath.Join(root, "run"),
	}
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := os.WriteFile(paths.SettingsFile(), []byte(`{"listenPort":7780,"feedUrl":"https://example.com","coresManifestUrl":"https://example.com/m.json"}`), 0o600); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	settings, err := config.NewSettingsStore(paths.SettingsFile())
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	bmgr := backup.NewManager(backup.Options{
		Paths:      paths,
		StagingDir: filepath.Join(root, "stage"),
	})

	srv := NewServer(ServerConfig{
		Settings:  settings,
		DevNoAuth: true,
		Backups:   bmgr,
	})
	h := srv.Handler()

	// 1. GET /api/system/backups/sections
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/backups/sections", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("sections status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. POST /api/system/backups/export
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/system/backups/export", bytes.NewBufferString(`{"sections":["core"]}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	archiveBytes := rec.Body.Bytes()
	if len(archiveBytes) == 0 {
		t.Fatal("expected non-empty archive bytes")
	}

	// 3. POST /api/system/backups/inspect (multipart)
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	part, err := mw.CreateFormFile("file", "backup.tar.gz")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(archiveBytes)); err != nil {
		t.Fatalf("copy archive: %v", err)
	}
	_ = mw.Close()

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/system/backups/inspect", &mp)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("inspect status=%d body=%s", rec.Code, rec.Body.String())
	}
	var insp backup.InspectResult
	if err := json.Unmarshal(rec.Body.Bytes(), &insp); err != nil {
		t.Fatalf("unmarshal inspect: %v", err)
	}
	if insp.StagingToken == "" || len(insp.Sections) != 1 || insp.Sections[0].ID != backup.SectionCore {
		t.Fatalf("unexpected inspect result: %+v", insp)
	}

	// 4. POST /api/system/backups/restore
	body, _ := json.Marshal(map[string]any{
		"stagingToken": insp.StagingToken,
		"sections":     []string{backup.SectionCore},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/system/backups/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. Snapshots: create + list + download + delete
	snap, err := bmgr.CreateAutoSnapshot(backup.KindPreUpdate, &backup.UpdateMeta{TargetVersion: "0.2.0", TargetBranch: "main"}, true)
	if err != nil {
		t.Fatalf("CreateAutoSnapshot: %v", err)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/snapshots", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list snapshots status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/snapshots/"+snap.ID+"/download", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("download snapshot status=%d len=%d", rec.Code, rec.Body.Len())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/system/snapshots/"+snap.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete snapshot status=%d body=%s", rec.Code, rec.Body.String())
	}
}
