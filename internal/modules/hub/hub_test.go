package hub

import (
	"context"
	"net"
	"path/filepath"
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
		EnableWG:           true,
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

func TestHubMultiTransportAndVKTurnFiles(t *testing.T) {
	tmp := t.TempDir()
	store, err := NewStore(filepath.Join(tmp, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctrlPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	mgr := NewManager(components.PlatformContext{}, store, filepath.Join(tmp, "state"))
	defer mgr.Stop(context.Background())

	ctx := context.Background()
	if err := mgr.CreateHub(ctx, CreateHubRequest{
		Name:          "Дом",
		ExternalHost:  "home.keenetic.pro",
		HubSubnet:     "10.188.0.1/24",
		ControlPort:   ctrlPort,
		EnableWG:      true,
		WGListenPort:  51820,
		EnableVKTurn:  true,
		VKTurnEngine:  TransportQWDTT,
		VKTurnUDPPort: 56100,
	}); err != nil {
		t.Fatalf("CreateHub multi-transport: %v", err)
	}

	wgNode, _, err := mgr.AddNode(ctx, AddNodeRequest{
		Name:      "Родители",
		Transport: TransportNDMSWG,
		Profile:   ProfileAdminOnly,
	})
	if err != nil {
		t.Fatalf("AddNode WG: %v", err)
	}
	if wgNode.TunnelIP != "10.188.0.2" {
		t.Fatalf("expected WG IP 10.188.0.2, got %s", wgNode.TunnelIP)
	}

	vtNode, vtInvStr, err := mgr.AddNode(ctx, AddNodeRequest{
		Name:      "Дача",
		Transport: TransportQWDTT,
		Profile:   ProfileBidirectional,
	})
	if err != nil {
		t.Fatalf("AddNode VK TURN: %v", err)
	}
	if vtNode.TunnelIP != "10.189.0.2" {
		t.Fatalf("expected VK TURN IP 10.189.0.2, got %s", vtNode.TunnelIP)
	}

	vtInv, err := DecodeInvite(vtInvStr)
	if err != nil {
		t.Fatalf("DecodeInvite VK TURN: %v", err)
	}
	if vtInv.HubTunIP != "10.189.0.1" || vtInv.VKTurn == nil || vtInv.VKTurn.Password == "" {
		t.Fatalf("unexpected VK TURN invite: %+v", vtInv)
	}

	// Проверяем генерацию hub-routes.json и passwords.json.
	routesPath := filepath.Join(tmp, "hub-routes.json")
	if err := writeHubVKTurnFiles(tmp, routesPath, TransportQWDTT, []HubNode{
		{ID: vtNode.ID, Name: vtNode.Name, TunnelIP: vtNode.TunnelIP, Password: vtNode.Password, ApprovedSubnets: []string{"192.168.9.0/24"}},
	}); err != nil {
		t.Fatalf("writeHubVKTurnFiles: %v", err)
	}
}
