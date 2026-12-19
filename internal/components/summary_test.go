package components

import (
	"github.com/nikpsov/keenloom/internal/cores"
	"testing"
)

type coreReporterStub struct {
	stubModule
	calls int
}

func (s *coreReporterStub) SummaryWithCores(status []cores.CoreStatus) RuntimeSummary {
	s.calls++
	return RuntimeSummary{TotalCount: 7}
}

func TestRefreshManifestSingleSummary(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/components.json")
	if err != nil {
		t.Fatal(err)
	}
	var events int
	mgr := NewManager(store, PlatformContext{PublishEvent: func(_ string, payload any) {
		events++
		views := payload.([]ComponentView)
		if len(views) != 1 || views[0].Summary == nil || views[0].Summary.TotalCount != 7 {
			t.Fatalf("bad event %v", payload)
		}
	}})
	stub := &coreReporterStub{}
	stub.desc = Descriptor{ID: "test", Name: "Test", Category: CategoryTunnels, Status: "stable"}
	mgr.Register(stub)
	if _, err := mgr.Install(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	stub.calls, events = 0, 0
	views, err := mgr.RefreshManifest(t.Context())
	if err != nil || len(views) != 1 || views[0].Summary.TotalCount != 7 || stub.calls != 1 || events != 1 {
		t.Fatal(err, views, stub.calls, events)
	}
}
