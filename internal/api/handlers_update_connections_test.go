package api

import (
	"net"
	"testing"
)

func TestUpdateConnectionFilter(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags net.Flags
		label string
		want  bool
	}{
		{"br0", net.FlagUp, "", false},
		{"eth2.1", net.FlagUp, "", false},
		{"eth2.2", net.FlagUp, "ISP", true},
		{"dummy0", 0, "", false},
		{"nwg0", net.FlagUp, "VPN", true},
		{"tun0", net.FlagUp | net.FlagPointToPoint, "", true},
		{"tun1", net.FlagPointToPoint, "VPN", false},
		{"lo", net.FlagUp | net.FlagLoopback, "loopback", false},
	} {
		if isUpdateConnection(net.Interface{Name: tc.name, Flags: tc.flags}, tc.label) != tc.want {
			t.Errorf("%s: want visible=%t", tc.name, tc.want)
		}
	}
}
