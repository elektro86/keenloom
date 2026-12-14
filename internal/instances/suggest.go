package instances

import (
	"context"
	"encoding/json"
	"fmt"
	goRuntime "runtime"
	"strings"

	"github.com/nikpsov/keenloom/internal/engines"
	"github.com/nikpsov/keenloom/internal/engines/qwdtt"
	"github.com/nikpsov/keenloom/internal/ndms"
	"github.com/nikpsov/keenloom/internal/netctrl"
)

const defaultServerPortStart = 56000

// ServerSuggestion — гарантированно свободные параметры для создания нового сервера.
type ServerSuggestion struct {
	Name           string `json:"name"`
	Engine         string `json:"engine"`
	UDPPort        int    `json:"udpPort"`
	WGPort         int    `json:"wgPort,omitempty"`     // для qwdtt: UDPPort + 1 (резерв под WG)
	DirectPort     int    `json:"directPort,omitempty"` // для qwdtt: UDPPort + 2 (резерв под Direct/-notls)
	RawPort        int    `json:"rawPort,omitempty"`    // для qwdtt: UDPPort + 3 (активный RAW)
	BindPort       int    `json:"bindPort,omitempty"`   // для mrtt: по умолчанию = UDPPort (если свободен по TCP)
	Subnet         string `json:"subnet"`
	DefaultWorkers int    `json:"defaultWorkers"`
	ExternalHost   string `json:"externalHost,omitempty"`
}

type parsedServerNetCfg struct {
	ExternalHost string `json:"externalHost"`
	Mode         string `json:"mode"`
	UDPPort      int    `json:"udpPort"`
	WGPort       int    `json:"wgPort"`
	DirectPort   int    `json:"directPort"`
	RawPort      int    `json:"rawPort"`
	BindPort     int    `json:"bindPort"`
	Subnet       string `json:"subnet"`
}

func parseServerNetCfg(inst engines.Instance) parsedServerNetCfg {
	var cfg parsedServerNetCfg
	_ = json.Unmarshal(inst.Config, &cfg)
	if cfg.UDPPort == 0 {
		cfg.UDPPort = defaultServerPortStart
	}
	return cfg
}

type labeledPort struct {
	port  int
	label string
}

func serverLabeledUDPPorts(inst engines.Instance) []labeledPort {
	if inst.Role != engines.RoleServer {
		return nil
	}
	cfg := parseServerNetCfg(inst)
	if cfg.UDPPort <= 0 {
		return nil
	}
	if inst.Engine != "qwdtt" {
		return []labeledPort{{port: cfg.UDPPort}}
	}
	mode := qwdtt.NormalizeServerMode(cfg.Mode)
	out := []labeledPort{{port: cfg.UDPPort, label: "DTLS"}}
	if mode == qwdtt.ModeWG || mode == qwdtt.ModeDual {
		wgPort := cfg.WGPort
		if wgPort <= 0 && cfg.UDPPort <= 65535-qwdtt.OffsetWGPort {
			wgPort = cfg.UDPPort + qwdtt.OffsetWGPort
		}
		if wgPort > 0 {
			out = append(out, labeledPort{port: wgPort, label: "WG"})
		}
		directPort := cfg.DirectPort
		if directPort == 0 && cfg.UDPPort <= 65535-qwdtt.OffsetDirect {
			directPort = cfg.UDPPort + qwdtt.OffsetDirect
		}
		if directPort > 0 {
			out = append(out, labeledPort{port: directPort, label: "Direct"})
		}
	}
	if mode == qwdtt.ModeRaw || mode == qwdtt.ModeDual {
		rawPort := cfg.RawPort
		if rawPort <= 0 && cfg.UDPPort <= 65535-qwdtt.OffsetRawPort {
			rawPort = cfg.UDPPort + qwdtt.OffsetRawPort
		}
		if rawPort > 0 {
			out = append(out, labeledPort{port: rawPort, label: "RAW"})
		}
	}
	return out
}

// serverPorts возвращает все UDP и TCP порты, которые резервирует серверный инстанс.
func serverPorts(inst engines.Instance) (udpPorts []int, tcpPorts []int) {
	if inst.Role != engines.RoleServer {
		return nil, nil
	}
	for _, lp := range serverLabeledUDPPorts(inst) {
		udpPorts = append(udpPorts, lp.port)
	}
	cfg := parseServerNetCfg(inst)
	if inst.Engine == "mrtt" && cfg.BindPort > 0 {
		tcpPorts = append(tcpPorts, cfg.BindPort)
	}
	return udpPorts, tcpPorts
}

func (m *Manager) getSystemPorts() netctrl.UsedPorts {
	if m.scanPortsFn != nil {
		return m.scanPortsFn()
	}
	return netctrl.ScanSystemPorts()
}

func (m *Manager) getRouterSubnets(ctx context.Context) []ndms.IfaceSubnet {
	if m.listSubnetsFn != nil {
		list, err := m.listSubnetsFn(ctx)
		if err == nil {
			return list
		}
		return nil
	}
	if m.opkgTun == nil {
		return nil
	}
	list, err := m.opkgTun.ListInterfaceSubnets(ctx)
	if err != nil {
		return nil
	}
	return list
}

// Suggest подбирает свободные имя, порты, подсеть и внешний хост для нового сервера.
func (m *Manager) Suggest(ctx context.Context, engine string) ServerSuggestion {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if engine != "qwdtt" {
		engine = "mrtt"
	}

	existing := m.store.List()
	sysPorts := m.getSystemPorts()
	routerSubnets := m.getRouterSubnets(ctx)

	usedNames := make(map[string]bool, len(existing))
	usedUDP := make(map[int]bool, len(sysPorts.UDP)+len(existing)*2)
	usedTCP := make(map[int]bool, len(sysPorts.TCP)+len(existing))
	for p := range sysPorts.UDP {
		usedUDP[p] = true
	}
	for p := range sysPorts.TCP {
		usedTCP[p] = true
	}

	var usedSubnets []string
	for _, s := range routerSubnets {
		if s.CIDR != "" {
			usedSubnets = append(usedSubnets, s.CIDR)
		}
	}

	var reusedHost string
	for _, inst := range existing {
		usedNames[strings.ToLower(strings.TrimSpace(inst.Name))] = true
		if inst.Role != engines.RoleServer {
			continue
		}
		up, tp := serverPorts(inst)
		for _, p := range up {
			usedUDP[p] = true
		}
		for _, p := range tp {
			usedTCP[p] = true
		}
		cfg := parseServerNetCfg(inst)
		if cfg.Subnet != "" {
			usedSubnets = append(usedSubnets, cfg.Subnet)
		}
		if reusedHost == "" && strings.TrimSpace(cfg.ExternalHost) != "" {
			reusedHost = strings.TrimSpace(cfg.ExternalHost)
		}
	}

	// 1. Уникальное имя: server-mrtt, server-mrtt-2, ... / server-qwdtt, server-qwdtt-2, ...
	baseName := "server-" + engine
	name := baseName
	for i := 2; usedNames[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s-%d", baseName, i)
	}

	// 2. Свободные порты (стартуем с 56000 с проверкой занятости в системе и среди серверов keenloom).
	udpPort := 0
	wgPort := 0
	directPort := 0
	bindPort := 0
	rawPort := 0
	if engine == "qwdtt" {
		// Канонический 4-портовый блок qWDTT: p (DTLS), p+1 (WG, резерв), p+2 (Direct, резерв), p+3 (RAW).
		udpPort = findFreeUDPBlock(usedUDP, defaultServerPortStart, 4, 10)
		if udpPort == 0 {
			udpPort = findFreeUDPBlock(usedUDP, defaultServerPortStart, 4, 1)
		}
		if udpPort == 0 {
			udpPort = findFreeUDPPairOffset(usedUDP, defaultServerPortStart, qwdtt.OffsetRawPort, 1)
		}
		if udpPort == 0 {
			udpPort = defaultServerPortStart
		}
		wgPort = udpPort + qwdtt.OffsetWGPort
		directPort = udpPort + qwdtt.OffsetDirect
		rawPort = udpPort + qwdtt.OffsetRawPort
	} else {
		// Для MRTT: оставляем текущую схему — ищем порт, свободный по UDP (желательно сразу и по TCP, чтобы UDP == TCP).
		udpPort = findFreeMRTTPort(usedUDP, usedTCP, defaultServerPortStart, 10)
		if udpPort == 0 {
			udpPort = findFreeUDPBlock(usedUDP, defaultServerPortStart, 1, 1)
		}
		if udpPort == 0 {
			udpPort = defaultServerPortStart
		}
		if !usedTCP[udpPort] {
			bindPort = udpPort
		} else {
			bindPort = findFreePort(usedTCP, udpPort+2)
			if bindPort == 0 {
				bindPort = udpPort + 2
			}
		}
	}

	// 3. Свободная подсеть из единого диапазона 10.77.66.1/24 .. 10.77.250.1/24.
	subnet := "10.77.66.1/24"
	for third := 66; third <= 250; third++ {
		cand := fmt.Sprintf("10.77.%d.1/24", third)
		conflict := false
		for _, used := range usedSubnets {
			if netctrl.CIDRsOverlap(cand, used) {
				conflict = true
				break
			}
		}
		if !conflict {
			subnet = cand
			break
		}
	}

	arch := goRuntime.GOARCH
	if m.cores != nil && m.cores.Arch() != "" {
		arch = m.cores.Arch()
	}

	return ServerSuggestion{
		Name:           name,
		Engine:         engine,
		UDPPort:        udpPort,
		WGPort:         wgPort,
		DirectPort:     directPort,
		RawPort:        rawPort,
		BindPort:       bindPort,
		Subnet:         subnet,
		DefaultWorkers: engines.DefaultWorkers(arch),
		ExternalHost:   reusedHost,
	}
}

func findFreeUDPPairOffset(used map[int]bool, start, offset, step int) int {
	for p := start; p <= 65000-offset; p += step {
		if !used[p] && !used[p+offset] {
			return p
		}
	}
	return 0
}

func findFreeUDPBlock(used map[int]bool, start, width, step int) int {
	for p := start; p <= 65000-width; p += step {
		ok := true
		for i := 0; i < width; i++ {
			if used[p+i] {
				ok = false
				break
			}
		}
		if ok {
			return p
		}
	}
	return 0
}

func findFreeMRTTPort(usedUDP, usedTCP map[int]bool, start, step int) int {
	for p := start; p <= 65000; p += step {
		if !usedUDP[p] && !usedTCP[p] {
			return p
		}
	}
	for p := start; p <= 65000; p += step {
		if !usedUDP[p] {
			return p
		}
	}
	return 0
}

func findFreePort(used map[int]bool, start int) int {
	for p := start; p <= 65000; p++ {
		if !used[p] {
			return p
		}
	}
	return 0
}

// validateInstance проверяет уникальность имени и отсутствие конфликтов портов/подсетей
// как с другими инстансами keenloom, так и с системой/роутером (awg-manager, LAN, WG и др.).
