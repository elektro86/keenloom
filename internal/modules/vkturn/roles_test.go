package vkturn

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nikpsov/keenloom/internal/components"
	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/engines"
	"github.com/nikpsov/keenloom/internal/instances"
)

func TestRemovalChecksDisabledConfigurations(t *testing.T) {
	p := components.PlatformContext{Paths: config.Paths{DataDir: t.TempDir()}}
	dir := p.Paths.ModuleDir(ModuleID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := instances.NewStore(filepath.Join(dir, "instances.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Save(engines.Instance{Engine: "mrtt", Role: "server", Name: "Home", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	m := NewModule()
	if m.CheckCoreRemoval(p, "mrtt", "server") == nil {
		t.Fatal("disabled configuration must protect its server")
	}
	if err = m.CheckCoreRemoval(p, "mrtt", "client"); err != nil {
		t.Fatal(err)
	}
	if err = m.CheckCoreRemoval(p, "qwdtt", "server"); err != nil {
		t.Fatal(err)
	}
}
