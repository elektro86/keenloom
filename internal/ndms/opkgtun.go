package ndms

import (
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type PolicyInfo struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Interfaces  []string `json:"interfaces"`
}

type WANInfo struct {
	ID         string `json:"id"`
	SystemName string `json:"systemName"`
	Address    string `json:"address"`
	Connected  bool   `json:"connected"`
	DefaultGW  bool   `json:"defaultGw,omitempty"`
	Type       string `json:"type,omitempty"`
}

type IfaceSubnet struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	CIDR        string `json:"cidr"`
}

type OpkgTunSpec struct {
	Name          string   // "OpkgTun2"
	Description   string   // max 256 UTF-8 bytes
	IP            string   // "10.75.0.14"
	Mask          string   // "255.255.255.255" или "255.255.255.0"
	MTU           int      // 1300
	Public        bool     // true = выход в политиках Keenetic
	IPGlobal      bool     // true = ip global auto
	PermitAll     bool     // true = ACL _WEBADMIN_<Name>
	EnableNAT     bool     // true = ip nat <Name> (для серверных интерфейсов)
	HotspotPolicy string   // политика маршрутизации для серверного интерфейса (ip hotspot policy <Name> <Policy>)
	Policies      []string // ["Policy0", ...]
}

// MaxOpkgTunIndex возвращает аппаратный потолок индексов OpkgTun на KeeneticOS 5.x.
func MaxOpkgTunIndex(arch string) int {
	a := strings.ToLower(arch)
	if strings.Contains(a, "mips") {
		return 16
	}
	return 49
}

// OpkgTunKernelName преобразует NDMS-имя OpkgTun3 в Linux-имя opkgtun3.
func OpkgTunKernelName(ndmsName string) string {
	return strings.ToLower(strings.TrimSpace(ndmsName))
}

type OpkgTunManager struct {
	rci        *Client
	isHeldFunc func(kernelName string) bool
}

func NewOpkgTunManager(rci *Client, isHeldFunc func(string) bool) *OpkgTunManager {
	return &OpkgTunManager{rci: rci, isHeldFunc: isHeldFunc}
}

// ListInterfaces запрашивает целиком /show/interface/ (никогда не делаем point-read!).
func (m *OpkgTunManager) ListInterfaces(ctx context.Context) (map[string]map[string]any, error) {
	var res map[string]map[string]any
	if err := m.rci.Get(ctx, "/show/interface/", &res); err != nil {
		return nil, err
	}
	return res, nil
}

// PreferredOpkgTunStart — начальный индекс для выделения OpkgTun,
// чтобы оставить 0..4 сторонним скриптам с жёстко зашитыми именами (например awg-manager).
const PreferredOpkgTunStart = 5

// AllocateFree выбирает первый свободный OpkgTunN, не занятый ни в NDMS, ни другим процессом.
// Сначала ищет в диапазоне 5..maxIdx, при исчерпании — откатывается к 0..4.
func (m *OpkgTunManager) AllocateFree(ctx context.Context, arch string, extraReserved map[string]bool) (string, error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return "", err
	}
	maxIdx := MaxOpkgTunIndex(arch)
	tryRange := func(from, to int) (string, bool) {
		for i := from; i <= to; i++ {
			name := fmt.Sprintf("OpkgTun%d", i)
			if _, exists := ifaces[name]; exists {
				continue
			}
			if extraReserved[name] {
				continue
			}
			if m.isHeldFunc != nil && m.isHeldFunc(OpkgTunKernelName(name)) {
				continue
			}
			return name, true
		}
		return "", false
	}
	if start := PreferredOpkgTunStart; start <= maxIdx {
		if name, ok := tryRange(start, maxIdx); ok {
			return name, nil
		}
		if name, ok := tryRange(0, start-1); ok {
			return name, nil
		}
	} else if name, ok := tryRange(0, maxIdx); ok {
		return name, nil
	}
	return "", fmt.Errorf("нет свободных слотов OpkgTun (лимит 0..%d)", maxIdx)
}

// EnsureCreated гарантирует существование интерфейса OpkgTunN в NDMS
// (создаёт kernel TUN opkgtunN силами NDMS) до открытия /dev/net/tun процессом.
func (m *OpkgTunManager) EnsureCreated(ctx context.Context, name string) error {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return err
	}
	if _, exists := ifaces[name]; exists {
		return nil
	}
	if err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{}},
	}, nil); err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	return m.waitInterface(ctx, name)
}

// EnsureUp создаёт (если отсутствует) и настраивает OpkgTunN через RCI.
func (m *OpkgTunManager) EnsureUp(ctx context.Context, spec OpkgTunSpec) error {
	if err := m.EnsureCreated(ctx, spec.Name); err != nil {
		return err
	}

	desc := truncateUTF8(spec.Description, 256)
	secLevel := map[string]any{"private": true}
	if spec.Public {
		secLevel = map[string]any{"public": true}
	}

	ifaceCfg := map[string]any{
		"description":    desc,
		"security-level": secLevel,
		"up":             true,
	}
	ipCfg := map[string]any{}
	if spec.IPGlobal {
		ipCfg["global"] = map[string]any{"auto": true}
	}
	if spec.IP != "" && spec.Mask != "" {
		ipCfg["address"] = map[string]any{"address": spec.IP, "mask": spec.Mask}
	}
	if spec.MTU > 0 {
		ipCfg["mtu"] = spec.MTU
		ipCfg["tcp"] = map[string]any{"adjust-mss": map[string]any{"pmtu": true}}
	}
	if len(ipCfg) > 0 {
		ifaceCfg["ip"] = ipCfg
	}

	if err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{spec.Name: ifaceCfg},
	}, nil); err != nil {
		return fmt.Errorf("configure %s: %w", spec.Name, err)
	}

	if spec.IPGlobal {
		// Без `ip route default <OpkgTunN>` NDMS не подставляет интерфейс как default-шлюз в таблицы политик.
		if err := m.rci.Post(ctx, map[string]any{"parse": fmt.Sprintf("ip route default %s", spec.Name)}, nil); err != nil {
			return fmt.Errorf("default route %s: %w", spec.Name, err)
		}
	} else {
		if err := m.ClearIPGlobal(ctx, spec.Name); err != nil {
			log.Printf("[ndms] ClearIPGlobal(%s): %v", spec.Name, err)
		}
	}

	if spec.PermitAll {
		if err := m.ensurePermitAllACL(ctx, spec.Name); err != nil {
			return err
		}
	}

	if spec.EnableNAT {
		_ = m.rci.Post(ctx, map[string]any{
			"ip": map[string]any{
				"nat": map[string]any{
					"interface": spec.Name,
				},
			},
		}, nil)
		// Для серверного интерфейса применяем (или сбрасываем) нативную политику маршрутизации ip hotspot policy.
		if pol := strings.TrimSpace(spec.HotspotPolicy); pol != "" && !strings.EqualFold(pol, "default") && !strings.EqualFold(pol, "none") {
			if err := m.SetHotspotPolicy(ctx, spec.Name, pol); err != nil {
				log.Printf("[ndms] SetHotspotPolicy(%s, %s): %v", spec.Name, pol, err)
			}
		} else {
			if err := m.ClearHotspotPolicy(ctx, spec.Name); err != nil {
				log.Printf("[ndms] ClearHotspotPolicy(%s): %v", spec.Name, err)
			}
		}
	}

	for _, pol := range spec.Policies {
		pol = strings.TrimSpace(pol)
		if pol == "" || strings.EqualFold(pol, "default") {
			continue
		}
		_ = m.rci.Post(ctx, map[string]any{
			"ip": map[string]any{
				"policy": map[string]any{
					pol: map[string]any{
						"permit": map[string]any{
							"global":    true,
							"interface": spec.Name,
							"order":     0,
						},
					},
				},
			},
		}, nil)
	}
	return nil
}

// RemoveFromPolicies удаляет интерфейс из указанных политик KeeneticOS (при снятии галочки в UI).
func (m *OpkgTunManager) RemoveFromPolicies(ctx context.Context, ifaceName string, policies []string) {
	if ifaceName == "" || len(policies) == 0 {
		return
	}
	for _, pol := range policies {
		pol = strings.TrimSpace(pol)
		if pol == "" || strings.EqualFold(pol, "default") {
			continue
		}
		_ = m.rci.Post(ctx, map[string]any{
			"ip": map[string]any{
				"policy": map[string]any{
					pol: map[string]any{
						"permit": map[string]any{
							"no":        true,
							"interface": ifaceName,
						},
					},
				},
			},
		}, nil)
	}
}

func (m *OpkgTunManager) ensurePermitAllACL(ctx context.Context, ifaceName string) error {
	aclName := "_WEBADMIN_" + ifaceName
	cmds := []string{
		fmt.Sprintf("access-list %s permit ip 0.0.0.0 0.0.0.0 0.0.0.0 0.0.0.0", aclName),
		fmt.Sprintf("interface %s ip access-group %s in", ifaceName, aclName),
		fmt.Sprintf("access-list %s auto-delete", aclName),
	}
	for _, cmd := range cmds {
		if err := m.rci.Post(ctx, map[string]any{"parse": cmd}, nil); err != nil && !IsToleratedDeleteError(err) {
			return fmt.Errorf("acl %s (%s): %w", ifaceName, cmd, err)
		}
	}
	return nil
}

// SetDown переводит интерфейс OpkgTunN в состояние down (up: false), чтобы остановленный
// или потерявший связь туннель не удерживал статус «в сети» в KeeneticOS и не мешал модему/WAN.
func (m *OpkgTunManager) SetDown(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{"up": false}},
	}, nil)
	if err != nil && !IsToleratedDeleteError(err) {
		return fmt.Errorf("down %s: %w", name, err)
	}
	return nil
}

// ClearIPGlobal снимает глобальный приоритет и маршрут по умолчанию с интерфейса OpkgTunN.
func (m *OpkgTunManager) ClearIPGlobal(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	_ = m.rci.Post(ctx, map[string]any{"parse": fmt.Sprintf("no ip route default %s", name)}, nil)
	err := m.rci.Post(ctx, map[string]any{"parse": fmt.Sprintf("interface %s no ip global", name)}, nil)
	if err != nil && !IsToleratedDeleteError(err) {
		return fmt.Errorf("no ip global %s: %w", name, err)
	}
	return nil
}

// SetHotspotPolicy привязывает интерфейс (например серверный OpkgTunN) к политике маршрутизации Keenetic
// (CLI: `ip hotspot policy <Name> <Policy>`).
func (m *OpkgTunManager) SetHotspotPolicy(ctx context.Context, ifaceName, policy string) error {
	ifaceName = strings.TrimSpace(ifaceName)
	policy = strings.TrimSpace(policy)
	if ifaceName == "" || policy == "" {
		return nil
	}
	err := m.rci.Post(ctx, map[string]any{
		"ip": map[string]any{
			"hotspot": map[string]any{
				"policy": map[string]any{
					"interface": ifaceName,
					"policy":    policy,
				},
			},
		},
	}, nil)
	if err != nil {
		return fmt.Errorf("hotspot policy %s -> %s: %w", ifaceName, policy, err)
	}
	return nil
}

// ClearHotspotPolicy снимает привязку интерфейса к политике маршрутизации (`ip hotspot no policy <Name>`).
func (m *OpkgTunManager) ClearHotspotPolicy(ctx context.Context, ifaceName string) error {
	ifaceName = strings.TrimSpace(ifaceName)
	if ifaceName == "" {
		return nil
	}
	err := m.rci.Post(ctx, map[string]any{
		"ip": map[string]any{
			"hotspot": map[string]any{
				"policy": map[string]any{
					"interface": ifaceName,
					"no":        true,
				},
			},
		},
	}, nil)
	if err != nil && !IsToleratedDeleteError(err) {
		return fmt.Errorf("clear hotspot policy %s: %w", ifaceName, err)
	}
	return nil
}

// SafeDelete выполняет безопасное удаление OpkgTun без C-ошибок в журнале NDM.
func (m *OpkgTunManager) SafeDelete(ctx context.Context, name string) error {
	// 1. Admin down & clear hotspot policy
	_ = m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{"up": false}},
	}, nil)
	_ = m.ClearHotspotPolicy(ctx, name)
	// 2. Clear default route, ip global & ip nat
	_ = m.rci.Post(ctx, map[string]any{"parse": fmt.Sprintf("no ip route default %s", name)}, nil)
	_ = m.rci.Post(ctx, map[string]any{"parse": fmt.Sprintf("interface %s no ip global", name)}, nil)
	_ = m.rci.Post(ctx, map[string]any{
		"ip": map[string]any{
			"nat": []map[string]any{{"no": true, "interface": name}},
		},
	}, nil)
	// 3. Delete interface record
	err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{"no": true}},
	}, nil)
	if err != nil && !IsToleratedDeleteError(err) {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}

func (m *OpkgTunManager) waitInterface(ctx context.Context, name string) error {
	for _, wait := range []time.Duration{200 * time.Millisecond, 500 * time.Millisecond, time.Second} {
		ifaces, err := m.ListInterfaces(ctx)
		if err == nil {
			if _, ok := ifaces[name]; ok {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return fmt.Errorf("interface %s did not appear in /show/interface/", name)
}

// ListPolicies возвращает политики доступа Keenetic (/show/rc/ip/policy).
func (m *OpkgTunManager) ListPolicies(ctx context.Context) ([]PolicyInfo, error) {
	var raw map[string]struct {
		Description string `json:"description"`
		Permit      []struct {
			No        bool   `json:"no"`
			Interface string `json:"interface"`
		} `json:"permit"`
	}
	if err := m.rci.Get(ctx, "/show/rc/ip/policy", &raw); err != nil {
		return nil, err
	}
	out := make([]PolicyInfo, 0, len(raw))
	for id, p := range raw {
		pi := PolicyInfo{ID: id, Description: p.Description}
		for _, perm := range p.Permit {
			if !perm.No && perm.Interface != "" {
				pi.Interfaces = append(pi.Interfaces, perm.Interface)
			}
		}
		out = append(out, pi)
	}
	return out, nil
}

// ListWANs возвращает подключённые WAN-интерфейсы роутера.
func (m *OpkgTunManager) ListWANs(ctx context.Context) ([]WANInfo, error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	var out []WANInfo
	for id, item := range ifaces {
		global, _ := item["global"].(bool)
		defaultGW, _ := item["defaultgw"].(bool)
		if !global && !defaultGW {
			continue
		}
		addr, _ := item["address"].(string)
		conn, _ := item["connected"].(string)
		sysName, _ := item["interface-name"].(string)
		typ, _ := item["type"].(string)
		out = append(out, WANInfo{
			ID:         id,
			SystemName: sysName,
			Address:    addr,
			Connected:  conn == "yes",
			DefaultGW:  defaultGW,
			Type:       typ,
		})
	}
	return out, nil
}

// ListInterfaceSubnets возвращает IPv4 CIDR всех интерфейсов роутера из /show/interface/.
func (m *OpkgTunManager) ListInterfaceSubnets(ctx context.Context) ([]IfaceSubnet, error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	var out []IfaceSubnet
	for id, item := range ifaces {
		addrStr, _ := item["address"].(string)
		maskStr, _ := item["mask"].(string)
		if addrStr == "" || maskStr == "" {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(addrStr)).To4()
		maskIP := net.ParseIP(strings.TrimSpace(maskStr)).To4()
		if ip == nil || maskIP == nil {
			continue
		}
		ones, bits := net.IPMask(maskIP).Size()
		if bits != 32 || ones <= 0 || ones > 32 {
			continue
		}
		ipNet := &net.IPNet{IP: ip.Mask(net.IPMask(maskIP)), Mask: net.IPMask(maskIP)}
		desc, _ := item["description"].(string)
		out = append(out, IfaceSubnet{
			Name:        id,
			Description: desc,
			CIDR:        ipNet.String(),
		})
	}
	return out, nil
}

// isFullKeenDNSDomain возвращает true для полного домена 3-го+ уровня (минимум 2 точки, например myrouter.crazedns.ru)
// и отсеивает голые корневые зоны 2-го уровня (crazedns.ru, keenetic.pro).
func isFullKeenDNSDomain(s string) bool {
	s = strings.Trim(strings.TrimSpace(s), ".")
	if s == "" || strings.ContainsAny(s, " \t/\\:") || strings.HasPrefix(strings.ToLower(s), "http") {
		return false
	}
	parts := strings.Split(s, ".")
	if len(parts) < 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
	}
	return true
}

func extractFullKeenDNS(ndns map[string]any) string {
	str := func(k string) string {
		if v, ok := ndns[k].(string); ok {
			return strings.Trim(strings.TrimSpace(v), ".")
		}
		return ""
	}
	if fqdn := str("fqdn"); isFullKeenDNSDomain(fqdn) {
		return fqdn
	}
	name := str("name")
	domain := str("domain")
	if isFullKeenDNSDomain(name) {
		return name
	}
	if name != "" && domain != "" {
		if strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(domain)) {
			if isFullKeenDNSDomain(name) {
				return name
			}
		} else {
			combined := name + "." + domain
			if isFullKeenDNSDomain(combined) {
				return combined
			}
		}
	}
	if isFullKeenDNSDomain(domain) {
		return domain
	}
	return ""
}

func parseKeenDNSFromRunningConfig(lines []string) string {
	var rcName, rcDomain string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		for _, prefix := range []string{"ndns name ", "cloud name "} {
			if strings.HasPrefix(line, prefix) {
				fields := strings.Fields(strings.TrimPrefix(line, prefix))
				if len(fields) > 0 {
					rcName = strings.Trim(fields[0], ".")
				}
			}
		}
		for _, prefix := range []string{"ndns domain ", "cloud domain "} {
			if strings.HasPrefix(line, prefix) {
				fields := strings.Fields(strings.TrimPrefix(line, prefix))
				if len(fields) > 0 {
					cand := strings.Trim(fields[0], ".")
					if isFullKeenDNSDomain(cand) {
						return cand
					}
					if strings.Contains(cand, ".") {
						rcDomain = cand
					}
				}
			}
		}
		if strings.HasPrefix(line, "ip http proxy ") {
			for _, f := range strings.Fields(strings.TrimPrefix(line, "ip http proxy ")) {
				cand := strings.Trim(f, ".")
				if isFullKeenDNSDomain(cand) {
					return cand
				}
			}
		}
	}
	if rcName != "" && rcDomain != "" {
		combined := rcName + "." + rcDomain
		if isFullKeenDNSDomain(combined) {
			return combined
		}
	}
	return ""
}

// GetKeenDNS пытается определить полный настроенный домен KeenDNS / Netcraze роутера через RCI.
func (m *OpkgTunManager) GetKeenDNS(ctx context.Context) string {
	// Способ 1: /show/ndns (предпочитаем fqdn или name + "." + domain, не возвращаем голую зону 2-го уровня).
	var ndns map[string]any
	if err := m.rci.Get(ctx, "/show/ndns", &ndns); err == nil {
		if fqdn := extractFullKeenDNS(ndns); fqdn != "" {
			return fqdn
		}
	}
	// Способ 2: /show/running-config (строки вида "ndns name ..." + "ndns domain ..." или полный fqdn).
	var rc struct {
		Message []string `json:"message"`
	}
	if err := m.rci.Get(ctx, "/show/running-config", &rc); err == nil {
		if fqdn := parseKeenDNSFromRunningConfig(rc.Message); fqdn != "" {
			return fqdn
		}
	}
	return ""
}

// RouterDNSInfo описывает обнаруженные DNS-настройки роутера (Bridge0, opkg dns-override, локальные слушатели).
type RouterDNSInfo struct {
	BridgeIP        string   `json:"bridgeIp,omitempty"`
	OpkgDNSOverride bool     `json:"opkgDnsOverride"`
	NameServers     []string `json:"nameServers,omitempty"`
	LocalListeners  []string `json:"localListeners,omitempty"`
}

// GetHomeBridgeIP возвращает IPv4-адрес домашнего сегмента (Bridge0 / Home), например "192.168.1.1".
func (m *OpkgTunManager) GetHomeBridgeIP(ctx context.Context) string {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return ""
	}
	if br0, ok := ifaces["Bridge0"]; ok {
		if addr, _ := br0["address"].(string); addr != "" {
			if ip := net.ParseIP(strings.TrimSpace(addr)).To4(); ip != nil {
				return ip.String()
			}
		}
	}
	for id, item := range ifaces {
		desc, _ := item["description"].(string)
		if strings.EqualFold(id, "Bridge0") || strings.EqualFold(strings.TrimSpace(desc), "Home") {
			if addr, _ := item["address"].(string); addr != "" {
				if ip := net.ParseIP(strings.TrimSpace(addr)).To4(); ip != nil {
					return ip.String()
				}
			}
		}
	}
	return ""
}

// DetectRouterDNS собирает информацию о домашнем DNS роутера без внешних форков.
func (m *OpkgTunManager) DetectRouterDNS(ctx context.Context) RouterDNSInfo {
	info := RouterDNSInfo{
		BridgeIP: m.GetHomeBridgeIP(ctx),
	}
	var rc struct {
		Message []string `json:"message"`
	}
	if err := m.rci.Get(ctx, "/show/running-config", &rc); err == nil {
		seenNS := map[string]bool{}
		for _, raw := range rc.Message {
			line := strings.TrimSpace(raw)
			if line == "opkg dns-override" {
				info.OpkgDNSOverride = true
			}
			if strings.HasPrefix(line, "ip name-server ") {
				fields := strings.Fields(strings.TrimPrefix(line, "ip name-server "))
				if len(fields) > 0 {
					if ip := net.ParseIP(fields[0]).To4(); ip != nil && !seenNS[ip.String()] {
						seenNS[ip.String()] = true
						info.NameServers = append(info.NameServers, ip.String())
					}
				}
			}
		}
	}
	if runtime.GOOS == "linux" {
		info.LocalListeners = scanLocalDNSListeners(info.BridgeIP)
	}
	return info
}

// scanLocalDNSListeners читает /proc/net/udp (без форков) и находит локальные DNS-демоны
// (SmartDNS, AdGuard Home, dnsmasq) на стандартных и альтернативных DNS-портах.
func scanLocalDNSListeners(bridgeIP string) []string {
	raw, err := os.ReadFile("/proc/net/udp")
	if err != nil {
		return nil
	}
	watchPorts := map[int]bool{53: true, 5353: true, 5335: true, 5300: true, 5354: true}
	seen := map[string]bool{}
	var out []string
	lines := strings.Split(string(raw), "\n")
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		addrHex, portHex, ok := strings.Cut(fields[1], ":")
		if !ok || len(addrHex) != 8 {
			continue
		}
		port64, err := strconv.ParseInt(portHex, 16, 32)
		if err != nil || !watchPorts[int(port64)] {
			continue
		}
		port := int(port64)
		b, err := hex.DecodeString(addrHex)
		if err != nil || len(b) != 4 {
			continue
		}
		// /proc/net/udp хранит IPv4 в host byte order (на arm64/mipsle — little-endian, на mips — big-endian).
		var ip net.IP
		if runtime.GOARCH == "mips" {
			ip = net.IPv4(b[0], b[1], b[2], b[3])
		} else {
			ip = net.IPv4(b[3], b[2], b[1], b[0])
		}
		host := ip.String()
		if host == "0.0.0.0" {
			if bridgeIP != "" {
				host = bridgeIP
			} else {
				host = "127.0.0.1"
			}
		}
		cand := fmt.Sprintf("%s:%d", host, port)
		if !seen[cand] {
			seen[cand] = true
			out = append(out, cand)
		}
	}
	return out
}

// GetHTTPPort возвращает HTTP-порт веб-интерфейса роутера из /show/running-config.
func (m *OpkgTunManager) GetHTTPPort(ctx context.Context) (int, bool) {
	var rc struct {
		Message []string `json:"message"`
	}
	if err := m.rci.Get(ctx, "/show/running-config", &rc); err != nil {
		return 80, false
	}
	for _, line := range rc.Message {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ip http port ") {
			var port int
			if _, err := fmt.Sscanf(line, "ip http port %d", &port); err == nil && port > 0 {
				return port, true
			}
		}
	}
	return 80, true
}

// CIDRToIPMask преобразует "10.77.66.1/24" -> ("10.77.66.1", "255.255.255.0").
func CIDRToIPMask(cidr string) (string, string, error) {
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", "", err
	}
	v4 := ip.To4()
	if v4 == nil {
		return "", "", fmt.Errorf("not ipv4 cidr: %s", cidr)
	}
	mask := net.IP(ipNet.Mask).To4()
	return v4.String(), mask.String(), nil
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for len(s) > maxBytes {
		_, size := len(s), 1
		for size < len(s) && (s[len(s)-size]&0xc0) == 0x80 {
			size++
		}
		s = s[:len(s)-size]
	}
	return s
}
