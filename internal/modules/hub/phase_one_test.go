package hub

import (
	"github.com/nikpsov/keenloom/internal/ndms"
	"reflect"
	"testing"
)

func TestStoreIsolatedCopies(t *testing.T) {
	cfg := benchmarkConfig()
	cfg.Hub.Nodes[0].Services = []NodeService{{Name: "svc"}}
	cfg.Hub.WG = &HubWGConfig{ASCEnabled: new(bool), Pending: &PendingTransport{ASC: &ndms.WireGuardASC{Jc: 1}}}
	cfg.Spoke = &SpokeConfig{Enabled: new(bool), RemotePeers: []RemotePeerInfo{{Subnets: []string{"lan"}, SubnetNames: map[string]string{"lan": "name"}}}}
	s := Store{cfg: cfg}
	a, b := s.Get(), s.Get()
	if !reflect.DeepEqual(a, cfg) {
		t.Fatal("copy lost fields")
	}
	*a.Hub.WG.ASCEnabled = true
	a.Hub.WG.Pending.ASC.Jc = 3
	a.Hub.AppliedRoutes["wg"][0] = "changed"
	n := &a.Hub.Nodes[0]
	n.Services[0].Name = "changed"
	n.Meta.Model = "changed"
	n.ApprovedSubnets[0] = "changed"
	delete(n.SubnetNames, "10.0.0.0/24")
	*a.Spoke.Enabled = true
	a.Spoke.RemotePeers[0].Subnets[0] = "changed"
	delete(a.Spoke.RemotePeers[0].SubnetNames, "lan")
	if *b.Hub.WG.ASCEnabled || b.Hub.WG.Pending.ASC.Jc != 1 || b.Hub.AppliedRoutes["wg"][0] != "10.0.0.0/24" || !reflect.DeepEqual(b.Hub.Nodes[1:], benchmarkConfig().Hub.Nodes[1:]) {
		t.Fatal("shared hub fields")
	}
	node := b.Hub.Nodes[0]
	if node.Services[0].Name != "svc" || node.Meta.Model != "KN" || node.ApprovedSubnets[0] != "10.0.0.0/24" || len(node.SubnetNames) != 1 {
		t.Fatal("shared node fields")
	}
	if *b.Spoke.Enabled || b.Spoke.RemotePeers[0].Subnets[0] != "lan" || len(b.Spoke.RemotePeers[0].SubnetNames) != 1 {
		t.Fatal("shared spoke fields")
	}
}

func benchmarkConfig() Config {
	h := &HubConfig{AppliedRoutes: map[string][]string{"wg": {"10.0.0.0/24"}}}
	for range 5 {
		h.Nodes = append(h.Nodes, HubNode{Meta: &NodeMeta{Model: "KN"}, ApprovedSubnets: []string{"10.0.0.0/24"}, SubnetNames: map[string]string{"10.0.0.0/24": "LAN"}})
	}
	return Config{Hub: h}
}
func BenchmarkPhaseOneGet(b *testing.B) {
	s := Store{cfg: benchmarkConfig()}
	for b.Loop() {
		s.Get()
	}
}
func BenchmarkPhaseOneSave(b *testing.B) {
	s := Store{path: b.TempDir() + "/hub.json"}
	cfg := benchmarkConfig()
	for b.Loop() {
		if err := s.Save(cfg); err != nil {
			b.Fatal(err)
		}
	}
}
