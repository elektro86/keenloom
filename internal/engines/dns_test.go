package engines

import "testing"

func TestParseDNSAddress(t *testing.T) {
	cases := []struct {
		in       string
		wantIP   string
		wantPort int
		wantOK   bool
	}{
		{"1.1.1.1", "1.1.1.1", 53, true},
		{"192.168.1.1:5353", "192.168.1.1", 5353, true},
		{"127.0.0.1:5300", "127.0.0.1", 5300, true},
		{"8.8.8.8, 1.1.1.1", "8.8.8.8", 53, true},
		{"", "", 0, false},
		{"0.0.0.0", "", 0, false},
		{"192.168.1.1:99999", "", 0, false},
		{"not-an-ip", "", 0, false},
	}
	for _, tc := range cases {
		ip, port, ok := ParseDNSAddress(tc.in)
		if ok != tc.wantOK || ip != tc.wantIP || port != tc.wantPort {
			t.Errorf("ParseDNSAddress(%q) = (%q, %d, %v), want (%q, %d, %v)", tc.in, ip, port, ok, tc.wantIP, tc.wantPort, tc.wantOK)
		}
	}
}

func TestNormalizeServerDNS(t *testing.T) {
	f := false
	tr := true

	// 1. Старый конфиг с пустым mode и 8.8.8.8 -> auto
	r := NormalizeServerDNS("", "8.8.8.8", nil, "10.73.0.1/24")
	if r.Mode != DNSModeAuto || !r.Intercept || r.ClientDNS != "10.73.0.1" || r.TargetAddr != "" {
		t.Fatalf("legacy auto mismatch: %+v", r)
	}

	// 2. Старый конфиг с кастомным DNS -> custom
	r = NormalizeServerDNS("", "192.168.1.2", nil, "10.73.0.1/24")
	if r.Mode != DNSModeCustom || !r.Intercept || r.ClientDNS != "192.168.1.2" || r.TargetAddr != "192.168.1.2:53" {
		t.Fatalf("legacy custom mismatch: %+v", r)
	}

	// 3. SmartDNS на 127.0.0.1:5353 -> клиент получает gwIP, роутер DNAT -> 127.0.0.1:5353
	r = NormalizeServerDNS(DNSModeCustom, "127.0.0.1:5353", &tr, "10.73.0.1/24")
	if r.Mode != DNSModeCustom || !r.Intercept || r.ClientDNS != "10.73.0.1" || r.TargetAddr != "127.0.0.1:5353" {
		t.Fatalf("smartdns loopback mismatch: %+v", r)
	}

	// 4. Custom с выключенным перехватом
	r = NormalizeServerDNS(DNSModeCustom, "94.140.14.14", &f, "10.73.0.1/24")
	if r.Mode != DNSModeCustom || r.Intercept || r.ClientDNS != "94.140.14.14" || r.TargetAddr != "" {
		t.Fatalf("custom no-intercept mismatch: %+v", r)
	}

	// 5. Passthrough
	r = NormalizeServerDNS(DNSModePassthrough, "", nil, "10.73.0.1/24")
	if r.Mode != DNSModePassthrough || r.Intercept || r.ClientDNS != "1.1.1.1" || r.TargetAddr != "" {
		t.Fatalf("passthrough mismatch: %+v", r)
	}
}
