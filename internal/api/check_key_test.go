package api

import (
	"github.com/nikpsov/keenloom/internal/config"
	"testing"
)

func TestUpdateCacheSeparatesSources(t *testing.T) {
	base := updateCacheKey(config.Settings{}, "main")
	for _, cfg := range []config.Settings{{GitHubRepo: "other/project"}, {FeedURL: "https://example.test"}, {UpdateDNS: "1.1.1.1"}, {UpdateConnection: "iface:ISP"}} {
		if updateCacheKey(cfg, "main") == base {
			t.Fatal("shared update source")
		}
	}
}
