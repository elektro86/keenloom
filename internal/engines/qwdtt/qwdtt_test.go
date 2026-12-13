package qwdtt

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/nikpsov/keenloom/internal/engines"
)

func TestQWDTTLinkCanonicalQueryRoundTrip(t *testing.T) {
	enc, err := EncodeLink(LinkPayload{
		Scheme:     "qwdtt",
		Name:       "Home Router",
		Host:       "109.106.138.237",
		DTLSPort:   55000,
		RawPort:    55001,
		ClientPort: 9000,
		Workers:    27,
		Mode:       "raw",
		Password:   "aab0682515ccb98c17886b95",
		VKHashes:   []string{"https://vk.ru/call/join/AbCdEf123"},
	})
	if err != nil {
		t.Fatalf("EncodeLink qwdtt: %v", err)
	}
	if !strings.HasPrefix(enc, "qwdtt://config?") || !strings.Contains(enc, "raw=55001") {
		t.Fatalf("expected canonical qwdtt://config?...&raw=55001, got %q", enc)
	}
	dec, err := DecodeLink(enc)
	if err != nil {
		t.Fatalf("DecodeLink qwdtt: %v", err)
	}
	if dec.Host != "109.106.138.237" || dec.DTLSPort != 55000 || dec.RawPort != 55001 || dec.Workers != 27 || dec.Mode != "raw" ||
		dec.Password != "aab0682515ccb98c17886b95" || dec.Name != "Home Router" ||
		len(dec.VKHashes) != 1 || dec.VKHashes[0] != "AbCdEf123" {
		t.Fatalf("unexpected canonical roundtrip: %+v", dec)
	}

	// Без явного RawPort должен подставляться канонический peer + 3 (56003).
	encDef, err := EncodeLink(LinkPayload{
		Scheme:   "qwdtt",
		Host:     "1.2.3.4",
		DTLSPort: 56000,
		Mode:     "raw",
		Password: "secret",
	})
	if err != nil {
		t.Fatalf("EncodeLink default raw: %v", err)
	}
	if !strings.Contains(encDef, "raw=56003") {
		t.Fatalf("expected default raw=56003 (peer+3), got %q", encDef)
	}
}

func TestQWDTTLinkColonAndJSONRoundTrip(t *testing.T) {
	// Colon IPv4 format
	raw := "qwdtt://1.2.3.4:56100:56101:9000:pass123:https://vk.ru/call/join/AbCdEf123"
	dec, err := DecodeLink(raw)
	if err != nil {
		t.Fatalf("DecodeLink colon: %v", err)
	}
	if dec.Host != "1.2.3.4" || dec.DTLSPort != 56100 || dec.Password != "pass123" || len(dec.VKHashes) != 1 || dec.VKHashes[0] != "AbCdEf123" {
		t.Fatalf("unexpected colon decode: %+v", dec)
	}

	// Legacy wdtt:// + IPv6 base64 JSON round-trip
	enc6, err := EncodeLink(LinkPayload{
		Scheme:   "wdtt",
		Host:     "2001:db8::1",
		DTLSPort: 56000,
		Password: "pw6",
		VKHashes: []string{"vk.com/call/join/HashXYZ"},
	})
	if err != nil {
		t.Fatalf("EncodeLink ipv6: %v", err)
	}
	dec6, err := DecodeLink(enc6)
	if err != nil {
		t.Fatalf("DecodeLink ipv6: %v", err)
	}
	if dec6.Scheme != "wdtt" || dec6.Host != "2001:db8::1" || dec6.VKHashes[0] != "HashXYZ" {
		t.Fatalf("unexpected ipv6 roundtrip: %+v", dec6)
	}
}

func FuzzDecodeQWDTTLink(f *testing.F) {
	f.Add("qwdtt://1.2.3.4:56100:56101:9000:pw:abc")
	f.Add("wdtt://invalid")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = DecodeLink(s)
	})
}

func TestQWDTTClientDefaultUnifiedObfs(t *testing.T) {
	ad := NewAdapter()
	dec, err := ad.DecodeLink("qwdtt://config?peer=1.2.3.4:56000&raw=56003&pass=secret&mode=raw")
	if err != nil {
		t.Fatalf("DecodeLink: %v", err)
	}
	var cfg ClientConfig
	if err := json.Unmarshal(dec.SuggestedClientConf, &cfg); err != nil {
		t.Fatalf("unmarshal suggested conf: %v", err)
	}
	if cfg.Obfs != "unified" {
		t.Fatalf("expected default obfs=unified, got %q", cfg.Obfs)
	}

	spec, err := ad.BuildClientSpec(
		context.Background(),
		&engines.Instance{
			ID:       "cli1",
			Role:     engines.RoleClient,
			Engine:   "qwdtt",
			AuthMode: engines.AuthVKTeams,
			Config:   dec.SuggestedClientConf,
		},
		"/tmp/tun.sock",
		t.TempDir(),
		func(_, bin string) string { return "/bin/" + bin },
		nil,
	)
	if err != nil {
		t.Fatalf("BuildClientSpec: %v", err)
	}
	idx := slices.Index(spec.Args, "-obfs")
	if idx < 0 || idx+1 >= len(spec.Args) || spec.Args[idx+1] != "unified" {
		t.Fatalf("expected -obfs unified in args, got %v", spec.Args)
	}
	if slices.Contains(spec.Args, "-listen") || slices.Contains(spec.Args, "-notls") {
		t.Fatalf("rawtun client must not bind -listen or pass -notls, got %v", spec.Args)
	}
}

func TestQWDTTServerModesSpecAndFirewallIsolation(t *testing.T) {
	ad := NewAdapter()
	users := []engines.ServerUser{{ID: "u1", Name: "Alice", Password: "secretpassword", Enabled: true, MaxWorkers: 18}}
	bins := func(_, bin string) string { return "/bin/" + bin }

	// 1. RAW-only: никаких WG-флагов, никакого WG-порта, никакой wdtt:// ссылки.
	rawCfg, _ := json.Marshal(ServerConfig{
		ExternalHost: "1.2.3.4",
		Mode:         ModeRaw,
		UDPPort:      56000,
		Subnet:       "10.77.66.1/24",
	})
	rawInst := &engines.Instance{ID: "srv-raw", Role: engines.RoleServer, Engine: "qwdtt", KernelIface: "opkgtun5", Config: rawCfg, Users: users}
	specRaw, fwRaw, err := ad.BuildServerSpec(context.Background(), rawInst, t.TempDir(), bins, nil)
	if err != nil {
		t.Fatalf("BuildServerSpec raw: %v", err)
	}
	if !slices.Contains(specRaw.Args, "-raw-only") {
		t.Fatalf("raw mode must pass -raw-only: %v", specRaw.Args)
	}
	for _, forbidden := range []string{"-wg-port", "-wg-iface", "-wg-addr", "-listen-direct"} {
		if slices.Contains(specRaw.Args, forbidden) {
			t.Fatalf("raw mode must NOT pass %s: %v", forbidden, specRaw.Args)
		}
	}
	if len(fwRaw.InternalUDPPorts) != 0 || !slices.Equal(fwRaw.ExtraUDPPorts, []int{56003}) || fwRaw.MTU != DefaultMTU {
		t.Fatalf("unexpected raw fw: %+v", fwRaw)
	}
	if wdttLink, _ := ad.EncodeWDTTUserLink(rawInst, &users[0]); wdttLink != "" {
		t.Fatalf("raw mode must not emit wdtt:// link, got %q", wdttLink)
	}

	// 2. WG-only: никакого RAW-листенера, wgPort только в InternalUDPPorts (не в ExtraUDPPorts!),
	// ссылка без &raw=, есть wdtt://.
	wgCfg, _ := json.Marshal(ServerConfig{
		ExternalHost: "1.2.3.4",
		Mode:         ModeWG,
		UDPPort:      56000,
		Subnet:       "10.77.66.1/24",
	})
	wgInst := &engines.Instance{ID: "srv-wg", Role: engines.RoleServer, Engine: "qwdtt", KernelIface: "opkgtun5", Config: wgCfg, Users: users}
	specWG, fwWG, err := ad.BuildServerSpec(context.Background(), wgInst, t.TempDir(), bins, nil)
	if err != nil {
		t.Fatalf("BuildServerSpec wg: %v", err)
	}
	for _, forbidden := range []string{"-raw-only", "-listen-raw", "-raw-iface"} {
		if slices.Contains(specWG.Args, forbidden) {
			t.Fatalf("wg mode must NOT pass %s: %v", forbidden, specWG.Args)
		}
	}
	for _, required := range []string{"-no-profile-api", "-wg-port", "-wg-iface", "-wg-addr", "-listen-direct"} {
		if !slices.Contains(specWG.Args, required) {
			t.Fatalf("wg mode must pass %s: %v", required, specWG.Args)
		}
	}
	if !slices.Equal(fwWG.ExtraUDPPorts, []int{56002}) || !slices.Equal(fwWG.InternalUDPPorts, []int{56001}) {
		t.Fatalf("wg firewall must open only Direct(56002) and keep WG(56001) internal: %+v", fwWG)
	}
	qLinkWG, err := ad.EncodeUserLink(wgInst, &users[0], "")
	if err != nil {
		t.Fatalf("EncodeUserLink wg: %v", err)
	}
	if strings.Contains(qLinkWG, "raw=") || !strings.Contains(qLinkWG, "mode=wg") || !strings.Contains(qLinkWG, "direct=56002") {
		t.Fatalf("unexpected wg qwdtt:// link: %q", qLinkWG)
	}
	wLinkWG, err := ad.EncodeWDTTUserLink(wgInst, &users[0])
	if err != nil || !strings.HasPrefix(wLinkWG, "wdtt://1.2.3.4:56000:56001:9000:secretpassword:") {
		t.Fatalf("unexpected wg wdtt:// link: %q (err=%v)", wLinkWG, err)
	}

	// 3. Dual (RAW + WG на одном OpkgTunN): один интерфейс и одна подсеть, все 3 внешних порта открыты,
	// wgPort строго внутренний, ссылка содержит raw= и direct= + есть wdtt://.
	dualCfg, _ := json.Marshal(ServerConfig{
		ExternalHost: "1.2.3.4",
		Mode:         ModeDual,
		UDPPort:      56000,
		Subnet:       "10.77.66.1/24",
	})
	dualInst := &engines.Instance{ID: "srv-dual", Role: engines.RoleServer, Engine: "qwdtt", KernelIface: "opkgtun5", Config: dualCfg, Users: users}
	specDual, fwDual, err := ad.BuildServerSpec(context.Background(), dualInst, t.TempDir(), bins, nil)
	if err != nil {
		t.Fatalf("BuildServerSpec dual: %v", err)
	}
	if slices.Contains(specDual.Args, "-raw-only") {
		t.Fatalf("dual mode must not pass -raw-only: %v", specDual.Args)
	}
	for _, required := range []string{"-no-profile-api", "-wg-port", "-wg-iface", "-raw-iface", "-wg-addr", "-tun-addr", "-listen-direct", "-listen-raw"} {
		if !slices.Contains(specDual.Args, required) {
			t.Fatalf("dual mode must pass %s: %v", required, specDual.Args)
		}
	}
	if !slices.Equal(fwDual.ExtraUDPPorts, []int{56002, 56003}) || !slices.Equal(fwDual.InternalUDPPorts, []int{56001}) {
		t.Fatalf("dual firewall unexpected: %+v", fwDual)
	}
	qLinkDual, err := ad.EncodeUserLink(dualInst, &users[0], "")
	if err != nil {
		t.Fatalf("EncodeUserLink dual: %v", err)
	}
	if !strings.Contains(qLinkDual, "raw=56003") || !strings.Contains(qLinkDual, "direct=56002") || !strings.Contains(qLinkDual, "mode=raw") {
		t.Fatalf("unexpected dual qwdtt:// link: %q", qLinkDual)
	}
	if wLinkDual, err := ad.EncodeWDTTUserLink(dualInst, &users[0]); err != nil || !strings.HasPrefix(wLinkDual, "wdtt://") {
		t.Fatalf("expected wdtt:// link in dual mode, got %q (err=%v)", wLinkDual, err)
	}
}

func TestQWDTTClientWGAndDirectSpecs(t *testing.T) {
	ad := NewAdapter()
	bins := func(_, bin string) string { return "/bin/" + bin }

	// Импорт ссылки без &raw=, но с &direct= -> автовыбор WG + Direct (-notls)
	decDirect, err := ad.DecodeLink("qwdtt://config?peer=1.2.3.4:56000&direct=56002&pass=secret")
	if err != nil {
		t.Fatalf("DecodeLink direct wg: %v", err)
	}
	var cfgDirect ClientConfig
	if err := json.Unmarshal(decDirect.SuggestedClientConf, &cfgDirect); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfgDirect.Mode != ModeWG || !cfgDirect.NoTLS || cfgDirect.PeerPort != 56002 || cfgDirect.DTLSPort != 56000 {
		t.Fatalf("unexpected decoded direct WG config: %+v", cfgDirect)
	}

	specDirect, err := ad.BuildClientSpec(context.Background(), &engines.Instance{
		ID: "c1", Role: engines.RoleClient, Engine: "qwdtt", AuthMode: engines.AuthVKTeams, Config: decDirect.SuggestedClientConf,
	}, "/tmp/tun.sock", t.TempDir(), bins, nil)
	if err != nil {
		t.Fatalf("BuildClientSpec direct: %v", err)
	}
	if !slices.Contains(specDirect.Args, "wgtun") || !slices.Contains(specDirect.Args, "-notls") || !slices.Contains(specDirect.Args, "1.2.3.4:56002") || !slices.Contains(specDirect.Args, "127.0.0.1:0") {
		t.Fatalf("unexpected direct wgtun args: %v", specDirect.Args)
	}

	// Импорт классической wdtt:// -> автовыбор WG + DTLS (без -notls)
	decDTLS, err := ad.DecodeLink("wdtt://1.2.3.4:56000:56001:9000:secret:abc")
	if err != nil {
		t.Fatalf("DecodeLink wdtt: %v", err)
	}
	var cfgDTLS ClientConfig
	_ = json.Unmarshal(decDTLS.SuggestedClientConf, &cfgDTLS)
	if cfgDTLS.Mode != ModeWG || cfgDTLS.NoTLS || cfgDTLS.DTLSPort != 56000 {
		t.Fatalf("unexpected decoded wdtt config: %+v", cfgDTLS)
	}
	specDTLS, err := ad.BuildClientSpec(context.Background(), &engines.Instance{
		ID: "c2", Role: engines.RoleClient, Engine: "qwdtt", AuthMode: engines.AuthVKTeams, Config: decDTLS.SuggestedClientConf,
	}, "/tmp/tun.sock", t.TempDir(), bins, nil)
	if err != nil {
		t.Fatalf("BuildClientSpec dtls: %v", err)
	}
	if !slices.Contains(specDTLS.Args, "wgtun") || slices.Contains(specDTLS.Args, "-notls") || !slices.Contains(specDTLS.Args, "1.2.3.4:56000") {
		t.Fatalf("unexpected dtls wgtun args: %v", specDTLS.Args)
	}
}

func TestVersionSupportsUnixAdmin(t *testing.T) {
	cases := []struct {
		ver  string
		want bool
	}{
		{"1.5.1-kl2", false},
		{"1.5.1-kl3", false},
		{"1.5.1-kl4", true},
		{"1.5.1-kl10", true},
		{"1.5.2-kl1", true},
		{"1.6.0", true},
		{"manual-upload", true},
		{"", false},
	}
	for _, tc := range cases {
		if got := versionSupportsUnixAdmin(tc.ver); got != tc.want {
			t.Errorf("versionSupportsUnixAdmin(%q) = %v, want %v", tc.ver, got, tc.want)
		}
	}
}
