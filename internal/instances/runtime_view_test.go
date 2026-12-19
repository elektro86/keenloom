package instances

import (
	"fmt"
	"github.com/nikpsov/keenloom/internal/engines"
	"testing"
)

func runtimeFixture() *Manager {
	m := &Manager{store: &Store{items: map[string]*engines.Instance{}}}
	for i := range 8 {
		id := fmt.Sprint(i)
		m.store.items[id] = &engines.Instance{ID: id, Name: "test", Role: engines.RoleServer, Engine: "mrtt", Config: make([]byte, 1024), Users: make([]engines.ServerUser, 10)}
	}
	return m
}
func TestRuntimeViews(t *testing.T) {
	m := runtimeFixture()
	full, slim := m.ListViews(), m.ListRuntime()
	if len(full) != len(slim) {
		t.Fatal(len(slim))
	}
	for i, v := range slim {
		f := full[i]
		if f.ID != v.ID || f.Name != v.Name || f.Role != v.Role || f.Engine != v.Engine || f.Runtime.State != v.Runtime.State {
			t.Fatal(v)
		}
	}
}
func BenchmarkRuntimeViews(b *testing.B) {
	m := runtimeFixture()
	b.Run("Full", func(b *testing.B) {
		for b.Loop() {
			m.ListViews()
		}
	})
	b.Run("Runtime", func(b *testing.B) {
		for b.Loop() {
			m.ListRuntime()
		}
	})
}
