package ndms

import "testing"

func TestUpdateConnectionLabels(t *testing.T) {
	labels := updateConnectionLabels(map[string]map[string]any{
		"Bridge0":    {"system-name": "br0", "description": "Home"},
		"ISP":        {"interface-name": "eth2.2", "global": true},
		"Wireguard1": {"description": "AWG"},
		"OpkgTun2":   {},
	})
	if labels["br0"] != "" || labels["eth2.2"] != "ISP" || labels["nwg1"] != "AWG" || labels["opkgtun2"] != "OpkgTun2" {
		t.Fatalf("unexpected labels: %v", labels)
	}
}
