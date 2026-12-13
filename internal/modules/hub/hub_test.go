package hub

import (
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nikpsov/keenloom/internal/components"
)

func TestGenerateWGKeyPairAndInvite(t *testing.T) {
	priv, pub, err := GenerateWGKeyPair()
	if err != nil {
		t.Fatalf("GenerateWGKeyPair: %v", err)
	}
	if len(priv) != 44 || len(pub) != 44 || priv == pub {
		t.Fatalf("unexpected wg keys: priv=%q pub=%q", priv, pub)
	}

	raw, err := EncodeInvite(InvitePayload{
		HubName:      "Дом",
		NodeName:     "Дача",
		Host:         "home.keenetic.pro",
		Transport:    TransportNDMSWG,
		Port:         51820,
		HubTunIP:     "10.188.0.1",
		NodeTunIP:    "10.188.0.2/32",
		CtrlPort:     9443,
		CtrlPin:      "pin123",
		NodeToken:    "tok123",
		HubSubnets:   []string{"192.168.10.0/24"},
		Profile:      ProfileBidirectional,
		WGPrivateKey: priv,
		WGHubPubKey:  pub,
	})
	if err != nil {
		t.Fatalf("EncodeInvite: %v", err)
	}
	dec, err := DecodeInvite(raw)
	if err != nil {
		t.Fatalf("DecodeInvite: %v", err)
	}
	if dec.HubName != "Дом" || dec.NodeTunIP != "10.188.0.2/32" || dec.Profile != ProfileBidirectional {
		t.Fatalf("decoded mismatch: %+v", dec)
	}
}

func TestHubCreateAddNodeAndCheckinEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	store, err := NewStore(filepath.Join(tmp, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Выберем свободный локальный TCP-порт для Control API.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctrlPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	mgr := NewManager(components.PlatformContext{}, store, filepath.Join(tmp, "state"))
	defer mgr.Stop(context.Background())

	ctx := context.Background()
	autoApprove := true
	if err := mgr.CreateHub(ctx, CreateHubRequest{
		Name:               "Дом",
		ExternalHost:       "home.keenetic.pro",
		HubSubnet:          "10.188.0.1/24",
		ControlPort:        ctrlPort,
		LocalSubnets:       []string{"192.168.10.0/24"},
		AutoApproveSubnets: &autoApprove,
		AllowSpokeToSpoke:  true,
		WGListenPort:       51820,
	}); err != nil {
		t.Fatalf("CreateHub: %v", err)
	}

	node, invStr, err := mgr.AddNode(ctx, AddNodeRequest{
		Name:              "Дача",
		Transport:         TransportNDMSWG,
		Profile:           ProfileBidirectional,
		AllowSpokeToSpoke: true,
	})
	if err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if node.TunnelIP != "10.188.0.2" {
		t.Fatalf("expected TunnelIP 10.188.0.2, got %s", node.TunnelIP)
	}

	inv, err := DecodeInvite(invStr)
	if err != nil {
		t.Fatalf("DecodeInvite: %v", err)
	}

	// Отправляем реальный HTTPS check-in на 127.0.0.1:<ctrlPort> с проверкой SPKI pin!
	resp, err := SendCheckin(ctx, "127.0.0.1", ctrlPort, inv.CtrlPin, inv.NodeToken, CheckinRequest{
		Model:           "Keenetic Runner 4G",
		OSVersion:       "5.02.A.0",
		KeenloomVer:     "0.3.0",
		KeenloomPort:    9000,
		NDMSHTTPPort:    80,
		RemoteAdmin:     true,
		ReportedSubnets: []string{"192.168.9.0/24", "0.0.0.0/0", "192.168.10.0/24"},
	})
	if err != nil {
		t.Fatalf("SendCheckin: %v", err)
	}
	if !resp.OK {
		t.Fatalf("expected OK response")
	}
	// 0.0.0.0/0 и конфликтующая 192.168.10.0/24 должны быть отброшены, остаться только 192.168.9.0/24.
	if len(resp.ApprovedSubnets) != 1 || resp.ApprovedSubnets[0] != "192.168.9.0/24" {
		t.Fatalf("unexpected ApprovedSubnets: %v", resp.ApprovedSubnets)
	}

	// Проверяем отказ при неверном SPKI pin.
	if _, err := SendCheckin(ctx, "127.0.0.1", ctrlPort, "wrong-pin", inv.NodeToken, CheckinRequest{}); err == nil {
		t.Fatal("expected SPKI pin mismatch error")
	}

	// Проверяем режим ручного одобрения подсетей.
	manual := false
	if err := mgr.UpdateHub(ctx, UpdateHubRequest{AutoApproveSubnets: &manual}); err != nil {
		t.Fatalf("UpdateHub: %v", err)
	}
	resp2, err := SendCheckin(ctx, "127.0.0.1", ctrlPort, inv.CtrlPin, inv.NodeToken, CheckinRequest{
		ReportedSubnets: []string{"192.168.9.0/24", "192.168.25.0/24"},
	})
	if err != nil {
		t.Fatalf("SendCheckin 2: %v", err)
	}
	if len(resp2.PendingSubnets) != 1 || resp2.PendingSubnets[0] != "192.168.25.0/24" {
		t.Fatalf("expected 192.168.25.0/24 in pending, got %v", resp2.PendingSubnets)
	}
	updated, err := mgr.ApproveNodeSubnets(ctx, node.ID, true)
	if err != nil {
		t.Fatalf("ApproveNodeSubnets: %v", err)
	}
	if len(updated.ApprovedSubnets) != 2 || len(updated.PendingSubnets) != 0 {
		t.Fatalf("after approve: approved=%v pending=%v", updated.ApprovedSubnets, updated.PendingSubnets)
	}
}

func TestHubSpokeViaTunnelExit(t *testing.T) {
	tmp := t.TempDir()
	store, err := NewStore(filepath.Join(tmp, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(components.PlatformContext{}, store, filepath.Join(tmp, "state"))
	defer mgr.Stop(context.Background())

	priv, pub, err := GenerateWGKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	invStr, err := EncodeInvite(InvitePayload{
		HubName:      "Дом",
		NodeName:     "Дача",
		Host:         "home.keenetic.pro",
		HubLanIP:     "192.168.10.1",
		Transport:    TransportNDMSWG,
		Port:         51820,
		HubTunIP:     "10.188.0.1",
		NodeTunIP:    "10.188.0.2/32",
		CtrlPort:     9443,
		CtrlPin:      "pin",
		NodeToken:    "tok",
		HubSubnets:   []string{"192.168.10.0/24"},
		Profile:      ProfileBidirectional,
		WGPrivateKey: priv,
		WGHubPubKey:  pub,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if err := mgr.ConnectSpoke(ctx, ConnectSpokeRequest{
		Invite:           invStr,
		LocalSubnets:     []string{"192.168.9.0/24"},
		ViaExitIface:     "OpkgTun5",
		ViaExitName:      "VK TURN Дом",
		EndpointOverride: "10.77.66.1",
	}); err != nil {
		t.Fatalf("ConnectSpoke via tunnel: %v", err)
	}
	st := mgr.GetStatus(ctx)
	if st.Role != RoleSpoke || st.Spoke == nil {
		t.Fatalf("expected spoke status, got %+v", st)
	}
	if st.Spoke.ViaExitIface != "OpkgTun5" || st.Spoke.EndpointOverride != "10.77.66.1" {
		t.Fatalf("unexpected via tunnel fields: %+v", st.Spoke)
	}
}

func TestPrefixTranslatorRoundTripAndChecksum(t *testing.T) {
	tr, err := NewPrefixTranslator("192.168.1.0/24", "192.168.109.0/24")
	if err != nil {
		t.Fatalf("NewPrefixTranslator: %v", err)
	}

	// Собираем минимальный IPv4 + UDP пакет (20 + 8 байт): src=192.168.1.80 -> dst=192.168.10.20.
	pkt := make([]byte, 28)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], 28)
	pkt[8] = 64
	pkt[9] = 17 // UDP
	copy(pkt[12:16], []byte{192, 168, 1, 80})
	copy(pkt[16:20], []byte{192, 168, 10, 20})
	binary.BigEndian.PutUint16(pkt[10:12], ipHeaderChecksum(pkt[:20]))
	// UDP header
	binary.BigEndian.PutUint16(pkt[20:22], 554)
	binary.BigEndian.PutUint16(pkt[22:24], 50000)
	binary.BigEndian.PutUint16(pkt[24:26], 8)
	binary.BigEndian.PutUint16(pkt[26:28], 0x1234)

	origIPSum := binary.BigEndian.Uint16(pkt[10:12])
	origUDPSum := binary.BigEndian.Uint16(pkt[26:28])

	if !tr.TranslateOutbound(pkt) {
		t.Fatal("expected outbound translation")
	}
	if got := net.IPv4(pkt[12], pkt[13], pkt[14], pkt[15]).String(); got != "192.168.109.80" {
		t.Fatalf("outbound src = %s, want 192.168.109.80", got)
	}
	if want := ipHeaderChecksum(pkt[:20]); binary.BigEndian.Uint16(pkt[10:12]) != want {
		t.Fatalf("IPv4 checksum mismatch after outbound: got 0x%x want 0x%x", binary.BigEndian.Uint16(pkt[10:12]), want)
	}

	// Обратный пакет: dst=192.168.109.80 -> должен стать 192.168.1.80.
	copy(pkt[16:20], pkt[12:16])
	copy(pkt[12:16], []byte{192, 168, 10, 20})
	binary.BigEndian.PutUint16(pkt[10:12], ipHeaderChecksum(pkt[:20]))
	if !tr.TranslateInbound(pkt) {
		t.Fatal("expected inbound translation")
	}
	if got := net.IPv4(pkt[16], pkt[17], pkt[18], pkt[19]).String(); got != "192.168.1.80" {
		t.Fatalf("inbound dst = %s, want 192.168.1.80", got)
	}
	if want := ipHeaderChecksum(pkt[:20]); binary.BigEndian.Uint16(pkt[10:12]) != want {
		t.Fatalf("IPv4 checksum mismatch after inbound")
	}
	_ = origIPSum
	_ = origUDPSum

	if got := DeriveNodeVirtualSubnet("10.100.0.2/32", nil); got != "10.100.2.0/24" {
		t.Fatalf("DeriveNodeVirtualSubnet = %s, want 10.100.2.0/24", got)
	}
	if sug := SuggestVirtualSubnet([]string{"10.100.2.0/24"}); sug != "10.100.3.0/24" {
		t.Fatalf("SuggestVirtualSubnet = %s, want 10.100.3.0/24", sug)
	}
}

func ipHeaderChecksum(hdr []byte) uint16 {
	var sum uint32
	for i := 0; i < len(hdr); i += 2 {
		if i == 10 {
			continue
		}
		sum += uint32(binary.BigEndian.Uint16(hdr[i : i+2]))
	}
	for (sum >> 16) != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func TestHubNodeReverseProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("proxied:" + r.URL.Path))
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	host, portStr, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(portStr)

	tmp := t.TempDir()
	store, err := NewStore(filepath.Join(tmp, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Save(Config{
		Role: RoleHub,
		Hub: &HubConfig{
			Name: "Дом",
			Nodes: []HubNode{
				{
					ID:       "n-1",
					Name:     "Дача",
					Enabled:  true,
					TunnelIP: host,
					Meta:     &NodeMeta{KeenloomPort: port, RemoteAdmin: true},
				},
			},
		},
	})

	mgr := NewManager(components.PlatformContext{}, store, filepath.Join(tmp, "state"))
	h := newAPIHandlers(mgr)

	mux := http.NewServeMux()
	mux.HandleFunc("/nodes/{id}/proxy/{target}/{rest...}", h.ProxyNode)

	req := httptest.NewRequest(http.MethodGet, "/nodes/n-1/proxy/keenloom/api/status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != "proxied:/api/status" {
		t.Fatalf("unexpected proxy response: code=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestGenerateDefaultASC(t *testing.T) {
	a := generateDefaultASC()
	if !a.IsSet() {
		t.Fatal("expected ASC to be set")
	}
	if a.Jc < 3 || a.Jc > 6 || a.Jmin >= a.Jmax || a.S1+56 == a.S2 {
		t.Fatalf("invalid ASC bounds: %+v", a)
	}
	seen := map[int]bool{a.H1: true, a.H2: true, a.H3: true, a.H4: true}
	if len(seen) != 4 {
		t.Fatalf("expected 4 unique H1..H4 values, got %+v", a)
	}
}
