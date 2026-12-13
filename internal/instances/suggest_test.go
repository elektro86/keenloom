package instances

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/engines"
	"github.com/nikpsov/keenloom/internal/engines/mrtt"
	"github.com/nikpsov/keenloom/internal/engines/qwdtt"
	"github.com/nikpsov/keenloom/internal/ndms"
	"github.com/nikpsov/keenloom/internal/netctrl"
)

func newTestManager(t *testing.T, sysPorts netctrl.UsedPorts, routerSubnets []ndms.IfaceSubnet) *Manager {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "instances.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	reg := engines.NewRegistry(mrtt.NewAdapter(), qwdtt.NewAdapter())
	m := NewManager(config.Paths{DataDir: dir, RunDir: dir}, store, reg, nil, nil, nil, nil, nil, nil)
	m.scanPortsFn = func() netctrl.UsedPorts { return sysPorts }
	m.listSubnetsFn = func(context.Context) ([]ndms.IfaceSubnet, error) { return routerSubnets, nil }
	return m
}

func TestSuggestAvoidsSystemAndExistingConflicts(t *testing.T) {
	// Имитируем занятые порты (например сторонний процесс на 56002/56003)
	// и занятую подсеть роутера 10.77.66.0/24.
	m := newTestManager(t,
		netctrl.UsedPorts{
			UDP: map[int]bool{56002: true, 56003: true},
			TCP: map[int]bool{56010: true},
		},
		[]ndms.IfaceSubnet{
			{Name: "Bridge0", Description: "Home", CIDR: "192.168.1.0/24"},
			{Name: "OpkgTun0", Description: "awg-manager", CIDR: "10.77.66.0/24"},
		},
	)

	// 1. Подбор для qwdtt: блок 56000..56003 занят (56002/56003) -> должен выбрать 56010 (wg=56011, direct=56012, raw=56013), подсеть 10.77.67.1/24.
	s1 := m.Suggest(context.Background(), "qwdtt")
	if s1.Name != "server-qwdtt" || s1.UDPPort != 56010 || s1.WGPort != 56011 || s1.DirectPort != 56012 || s1.RawPort != 56013 || s1.Subnet != "10.77.67.1/24" {
		t.Fatalf("unexpected qwdtt suggestion #1: %+v", s1)
	}

	// Создаём этот сервер.
	cfg1, _ := json.Marshal(map[string]any{
		"externalHost": "109.106.138.237",
		"udpPort":      s1.UDPPort,
		"subnet":       s1.Subnet,
	})
	if _, err := m.Create(context.Background(), engines.Instance{
		Name:    s1.Name,
		Role:    engines.RoleServer,
		Engine:  "qwdtt",
		Enabled: false,
		Config:  cfg1,
	}); err != nil {
		t.Fatalf("Create server #1: %v", err)
	}

	// 2. Повторный подбор для qwdtt: имя -> server-qwdtt-2, порт -> 56020..56023, подсеть -> 10.77.68.1/24, хост переиспользован.
	s2 := m.Suggest(context.Background(), "qwdtt")
	if s2.Name != "server-qwdtt-2" || s2.UDPPort != 56020 || s2.WGPort != 56021 || s2.DirectPort != 56022 || s2.RawPort != 56023 || s2.Subnet != "10.77.68.1/24" || s2.ExternalHost != "109.106.138.237" {
		t.Fatalf("unexpected qwdtt suggestion #2: %+v", s2)
	}

	// 3. Подбор для mrtt: UDP 56000 и TCP 56000 свободны -> bindPort == udpPort == 56000!
	sM := m.Suggest(context.Background(), "mrtt")
	if sM.Name != "server-mrtt" || sM.UDPPort != 56000 || sM.BindPort != 56000 || sM.Subnet != "10.77.68.1/24" {
		t.Fatalf("unexpected mrtt suggestion: %+v", sM)
	}
}

func TestValidateRejectsDuplicateNamePortsAndSubnets(t *testing.T) {
	m := newTestManager(t,
		netctrl.UsedPorts{
			UDP: map[int]bool{56003: true},
			TCP: map[int]bool{56009: true},
		},
		[]ndms.IfaceSubnet{
			{Name: "OpkgTun5", Description: "awg", CIDR: "10.88.0.0/24"},
		},
	)

	cfgBase, _ := json.Marshal(map[string]any{
		"externalHost": "1.2.3.4",
		"udpPort":      56200,
		"subnet":       "10.77.70.1/24",
	})
	created, err := m.Create(context.Background(), engines.Instance{
		Name:    "srv-qwdtt",
		Role:    engines.RoleServer,
		Engine:  "qwdtt",
		Enabled: false,
		Config:  cfgBase,
	})
	if err != nil {
		t.Fatalf("Create base server: %v", err)
	}

	// Дубликат имени (case-insensitive)
	cfgOther, _ := json.Marshal(map[string]any{"udpPort": 56300, "subnet": "10.77.71.1/24"})
	if _, err := m.Create(context.Background(), engines.Instance{
		Name: "SRV-QWDTT", Role: engines.RoleServer, Engine: "mrtt", Config: cfgOther,
	}); err == nil || !strings.Contains(err.Error(), "уже существует") {
		t.Fatalf("expected duplicate name error, got: %v", err)
	}

	// Конфликт с RAW-портом qWDTT (56203 = 56200+3)
	cfgRawConflict, _ := json.Marshal(map[string]any{"udpPort": 56203, "subnet": "10.77.71.1/24"})
	if _, err := m.Create(context.Background(), engines.Instance{
		Name: "srv-mrtt", Role: engines.RoleServer, Engine: "mrtt", Config: cfgRawConflict,
	}); err == nil || !strings.Contains(err.Error(), "56203") {
		t.Fatalf("expected RAW port 56203 conflict, got: %v", err)
	}

	// Конфликт с системным UDP портом (56003 = 56000+3)
	cfgSysPort, _ := json.Marshal(map[string]any{"udpPort": 56000, "subnet": "10.77.71.1/24"})
	if _, err := m.Create(context.Background(), engines.Instance{
		Name: "srv-qwdtt-2", Role: engines.RoleServer, Engine: "qwdtt", Config: cfgSysPort,
	}); err == nil || !strings.Contains(err.Error(), "56003") {
		t.Fatalf("expected system UDP 56003 conflict for qwdtt raw port, got: %v", err)
	}

	// Конфликт с подсетью роутера (10.88.0.0/24)
	cfgRouterSub, _ := json.Marshal(map[string]any{"udpPort": 56300, "subnet": "10.88.0.1/24"})
	if _, err := m.Create(context.Background(), engines.Instance{
		Name: "srv-mrtt-sub", Role: engines.RoleServer, Engine: "mrtt", Config: cfgRouterSub,
	}); err == nil || !strings.Contains(err.Error(), "OpkgTun5") {
		t.Fatalf("expected router subnet conflict with OpkgTun5, got: %v", err)
	}

	// Редактирование самого себя без смены порта/имени должно проходить без ложного конфликта.
	newName := "srv-qwdtt"
	if _, err := m.Update(context.Background(), created.ID, InstancePatch{Name: &newName}); err != nil {
		t.Fatalf("Update self failed unexpectedly: %v", err)
	}
}

func TestValidateDualAndWGServerPortsAndSelfInternalPort(t *testing.T) {
	// Порт 56051 имитирует уже слушающий loopback WG-порт запущенного сервера.
	m := newTestManager(t,
		netctrl.UsedPorts{UDP: map[int]bool{56050: true, 56051: true, 56052: true, 56053: true}},
		nil,
	)

	// Создаём Dual-сервер на свободном блоке 56100..56103.
	dualCfg, _ := json.Marshal(map[string]any{
		"externalHost": "1.2.3.4",
		"mode":         "dual",
		"udpPort":      56100,
		"subnet":       "10.77.80.1/24",
	})
	srv, err := m.Create(context.Background(), engines.Instance{
		Name: "srv-dual", Role: engines.RoleServer, Engine: "qwdtt", Config: dualCfg,
	})
	if err != nil {
		t.Fatalf("Create dual server: %v", err)
	}

	// Другой сервер не может занять ни WG-порт (56101), ни Direct-порт (56102), ни RAW-порт (56103).
	for _, port := range []int{56101, 56102, 56103} {
		conflictCfg, _ := json.Marshal(map[string]any{"udpPort": port, "subnet": "10.77.81.1/24"})
		if _, err := m.Create(context.Background(), engines.Instance{
			Name: "other", Role: engines.RoleServer, Engine: "mrtt", Config: conflictCfg,
		}); err == nil {
			t.Fatalf("expected conflict on port %d reserved by dual server", port)
		}
	}

	// Редактирование запущенного Dual-сервера на занятых собой портах (включая internalUDPPorts 56051) не должно падать.
	m.mu.Lock()
	m.running[srv.ID] = &runningEntry{
		fwRule:           &netctrl.ServerFirewallRule{UDPPort: 56050, ExtraUDPPorts: []int{56052, 56053}},
		internalUDPPorts: []int{56051},
	}
	m.mu.Unlock()
	movedCfg, _ := json.Marshal(map[string]any{
		"mode":    "dual",
		"udpPort": 56050,
	})
	if _, err := m.Update(context.Background(), srv.ID, InstancePatch{Config: movedCfg}); err != nil {
		t.Fatalf("Update running dual server with own internal WG port failed: %v", err)
	}
}
