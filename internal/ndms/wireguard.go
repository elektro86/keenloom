package ndms

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

const (
	PreferredWireGuardStart = 5
	MaxWireGuardIndex       = 31
)

// WireGuardASC описывает нативные параметры обфускации AmneziaWG (`wireguard asc`) в KeeneticOS 5.x.
type WireGuardASC struct {
	Jc   int `json:"jc,omitempty"`
	Jmin int `json:"jmin,omitempty"`
	Jmax int `json:"jmax,omitempty"`
	S1   int `json:"s1,omitempty"`
	S2   int `json:"s2,omitempty"`
	H1   int `json:"h1,omitempty"`
	H2   int `json:"h2,omitempty"`
	H3   int `json:"h3,omitempty"`
	H4   int `json:"h4,omitempty"`
}

func (a *WireGuardASC) IsSet() bool {
	if a == nil {
		return false
	}
	return a.Jc > 0 || a.S1 > 0 || a.S2 > 0 || a.H1 > 0 || a.H2 > 0 || a.H3 > 0 || a.H4 > 0
}

// WireGuardPeerSpec описывает одного пира нативного интерфейса WireguardN в NDMS.
type WireGuardPeerSpec struct {
	PublicKey    string   `json:"publicKey"`
	PresharedKey string   `json:"presharedKey,omitempty"`
	Description  string   `json:"description,omitempty"`
	Endpoint     string   `json:"endpoint,omitempty"` // "host:port"
	AllowedIPs   []string `json:"allowedIps"`         // ["10.188.0.2/32", "192.168.9.0/24"]
	Keepalive    int      `json:"keepalive,omitempty"`
}

// WireGuardSpec описывает параметры создания и настройки интерфейса WireguardN в NDMS.
type WireGuardSpec struct {
	Name        string              `json:"name"` // "Wireguard5"
	Description string              `json:"description"`
	PrivateKey  string              `json:"privateKey"`
	ListenPort  int                 `json:"listenPort,omitempty"`
	IP          string              `json:"ip"`   // "10.188.0.1"
	Mask        string              `json:"mask"` // "255.255.255.0" или "255.255.255.255"
	MTU         int                 `json:"mtu,omitempty"`
	ASC         *WireGuardASC       `json:"asc,omitempty"`
	Peers       []WireGuardPeerSpec `json:"peers,omitempty"`
}

// WireGuardPeerStats содержит on-demand статистику пира из `/show/interface/`.
type WireGuardPeerStats struct {
	PublicKey     string `json:"publicKey"`
	Remote        string `json:"remote,omitempty"`
	LastHandshake int64  `json:"lastHandshake,omitempty"` // секунд назад (или timestamp NDMS)
	RxBytes       int64  `json:"rxBytes,omitempty"`
	TxBytes       int64  `json:"txBytes,omitempty"`
	Online        bool   `json:"online"`
}

// HasWireGuardComponent проверяет наличие системного компонента WireGuard в прошивке KeeneticOS.
func (m *OpkgTunManager) HasWireGuardComponent(ctx context.Context) bool {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/etc/components.xml"); err == nil {
			s := strings.ToLower(string(raw))
			if strings.Contains(s, "wireguard") {
				return true
			}
		}
	}
	// Fallback через RCI /show/interface/ (если уже есть Wireguard-интерфейс) или /show/rc/interface.
	if ifaces, err := m.ListInterfaces(ctx); err == nil {
		for name, item := range ifaces {
			if strings.HasPrefix(name, "Wireguard") {
				return true
			}
			if typ, _ := item["type"].(string); strings.EqualFold(typ, "Wireguard") {
				return true
			}
		}
	}
	var comps map[string]any
	if err := m.rci.Get(ctx, "/show/components", &comps); err == nil {
		for k := range comps {
			if strings.Contains(strings.ToLower(k), "wireguard") {
				return true
			}
		}
	}
	return false
}

// AllocateFreeWireGuard выбирает первый свободный интерфейс WireguardN (начиная с Wireguard5, затем 0..4).
func (m *OpkgTunManager) AllocateFreeWireGuard(ctx context.Context, extraReserved map[string]bool) (string, error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return "", err
	}
	tryRange := func(from, to int) (string, bool) {
		for i := from; i <= to; i++ {
			name := fmt.Sprintf("Wireguard%d", i)
			if _, exists := ifaces[name]; exists {
				continue
			}
			if extraReserved[name] {
				continue
			}
			return name, true
		}
		return "", false
	}
	if name, ok := tryRange(PreferredWireGuardStart, MaxWireGuardIndex); ok {
		return name, nil
	}
	if name, ok := tryRange(0, PreferredWireGuardStart-1); ok {
		return name, nil
	}
	return "", fmt.Errorf("нет свободных слотов Wireguard (лимит 0..%d)", MaxWireGuardIndex)
}

// ResolveKernelName возвращает Linux-имя интерфейса (например "nwg5" для "Wireguard5" или "opkgtun5" для "OpkgTun5").
func (m *OpkgTunManager) ResolveKernelName(ctx context.Context, ndmsName string) string {
	ndmsName = strings.TrimSpace(ndmsName)
	if ndmsName == "" {
		return ""
	}
	if ifaces, err := m.ListInterfaces(ctx); err == nil {
		if item, ok := ifaces[ndmsName]; ok {
			if sysName, _ := item["interface-name"].(string); strings.TrimSpace(sysName) != "" {
				return strings.TrimSpace(sysName)
			}
		}
	}
	if strings.HasPrefix(ndmsName, "Wireguard") {
		return "nwg" + strings.TrimPrefix(ndmsName, "Wireguard")
	}
	return strings.ToLower(ndmsName)
}

// EnsureWireGuardUp создаёт (если отсутствует) и настраивает нативный интерфейс WireguardN в NDMS.
func (m *OpkgTunManager) EnsureWireGuardUp(ctx context.Context, spec WireGuardSpec) error {
	if strings.TrimSpace(spec.Name) == "" {
		return fmt.Errorf("не указано имя интерфейса Wireguard")
	}
	if err := m.EnsureCreated(ctx, spec.Name); err != nil {
		return err
	}
	desc := truncateUTF8(spec.Description, 256)
	mtu := spec.MTU
	if mtu <= 0 {
		mtu = 1360
	}
	wgCfg := map[string]any{}
	if strings.TrimSpace(spec.PrivateKey) != "" {
		wgCfg["private-key"] = strings.TrimSpace(spec.PrivateKey)
	}
	if spec.ListenPort > 0 {
		wgCfg["listen-port"] = spec.ListenPort
	}
	ifaceCfg := map[string]any{
		"description":    desc,
		"security-level": map[string]any{"private": true},
		"ip": map[string]any{
			"address": map[string]any{"address": spec.IP, "mask": spec.Mask},
			"mtu":     mtu,
			"tcp":     map[string]any{"adjust-mss": map[string]any{"pmtu": true}},
		},
		"up": true,
	}
	if len(wgCfg) > 0 {
		ifaceCfg["wireguard"] = wgCfg
	}
	if err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{spec.Name: ifaceCfg},
	}, nil); err != nil {
		return fmt.Errorf("configure %s: %w", spec.Name, err)
	}

	if spec.ASC.IsSet() {
		ascCmd := fmt.Sprintf("interface %s wireguard asc %d %d %d %d %d %d %d %d %d",
			spec.Name,
			spec.ASC.Jc, spec.ASC.Jmin, spec.ASC.Jmax,
			spec.ASC.S1, spec.ASC.S2,
			spec.ASC.H1, spec.ASC.H2, spec.ASC.H3, spec.ASC.H4,
		)
		if err := m.rci.Post(ctx, map[string]any{"parse": ascCmd}, nil); err != nil {
			return fmt.Errorf("configure asc %s: %w", spec.Name, err)
		}
	}

	if len(spec.Peers) > 0 {
		if err := m.SyncWireGuardPeers(ctx, spec.Name, spec.Peers, nil); err != nil {
			return err
		}
	}
	return nil
}

// SyncWireGuardPeers синхронизирует пиры на интерфейсе WireguardN без перезапуска самого интерфейса.
func (m *OpkgTunManager) SyncWireGuardPeers(ctx context.Context, ifaceName string, desired []WireGuardPeerSpec, prevPubKeys []string) error {
	ifaceName = strings.TrimSpace(ifaceName)
	if ifaceName == "" {
		return nil
	}
	desiredSet := make(map[string]bool, len(desired))
	for _, p := range desired {
		pk := strings.TrimSpace(p.PublicKey)
		if pk != "" {
			desiredSet[pk] = true
		}
	}
	for _, oldKey := range prevPubKeys {
		oldKey = strings.TrimSpace(oldKey)
		if oldKey != "" && !desiredSet[oldKey] {
			cmd := fmt.Sprintf("interface %s wireguard no peer %s", ifaceName, oldKey)
			_ = m.rci.Post(ctx, map[string]any{"parse": cmd}, nil)
		}
	}

	for _, p := range desired {
		pk := strings.TrimSpace(p.PublicKey)
		if pk == "" {
			continue
		}
		// Пересоздаём allow-ips чисто через переинициализацию пира при изменении списка подсетей.
		peerObj := map[string]any{
			"key": pk,
		}
		if d := truncateUTF8(strings.TrimSpace(p.Description), 128); d != "" {
			peerObj["comment"] = d
		}
		if ep := strings.TrimSpace(p.Endpoint); ep != "" {
			peerObj["endpoint"] = map[string]any{"address": ep}
		}
		if p.Keepalive > 0 {
			peerObj["keepalive-interval"] = map[string]any{"interval": p.Keepalive}
		}
		if psk := strings.TrimSpace(p.PresharedKey); psk != "" {
			peerObj["preshared-key"] = psk
		}
		var allowIPs []map[string]any
		for _, rawCIDR := range p.AllowedIPs {
			_, netIP, maskStr, err := NormalizeNetworkCIDR(rawCIDR)
			if err != nil {
				continue
			}
			allowIPs = append(allowIPs, map[string]any{
				"address": netIP,
				"mask":    maskStr,
			})
		}
		if len(allowIPs) > 0 {
			peerObj["allow-ips"] = allowIPs
		}
		if err := m.rci.Post(ctx, map[string]any{
			"interface": map[string]any{
				ifaceName: map[string]any{
					"wireguard": map[string]any{
						"peer": []map[string]any{peerObj},
					},
				},
			},
		}, nil); err != nil {
			return fmt.Errorf("sync wg peer %s on %s: %w", pk, ifaceName, err)
		}
	}
	return nil
}

// SafeDeleteWireGuard безопасно выключает и удаляет интерфейс WireguardN из NDMS.
func (m *OpkgTunManager) SafeDeleteWireGuard(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	_ = m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{"up": false}},
	}, nil)
	err := m.rci.Post(ctx, map[string]any{
		"interface": map[string]any{name: map[string]any{"no": true}},
	}, nil)
	if err != nil && !IsToleratedDeleteError(err) {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}

// GetWireGuardStatus читает on-demand статистику пиров WireguardN из `/show/interface/`.
func (m *OpkgTunManager) GetWireGuardStatus(ctx context.Context, ifaceName string) ([]WireGuardPeerStats, error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	item, ok := ifaces[ifaceName]
	if !ok {
		return nil, nil
	}
	wgRaw, _ := item["wireguard"].(map[string]any)
	if wgRaw == nil {
		return nil, nil
	}
	peersRaw, _ := wgRaw["peer"].([]any)
	out := make([]WireGuardPeerStats, 0, len(peersRaw))
	for _, pr := range peersRaw {
		pm, ok := pr.(map[string]any)
		if !ok {
			continue
		}
		pk, _ := pm["public-key"].(string)
		if pk == "" {
			pk, _ = pm["key"].(string)
		}
		if pk == "" {
			continue
		}
		remote, _ := pm["remote"].(string)
		online, _ := pm["online"].(bool)
		hs := toInt64(pm["last-handshake"])
		rx := toInt64(pm["rxbytes"])
		tx := toInt64(pm["txbytes"])
		if !online && hs > 0 && hs < 180 {
			online = true
		}
		out = append(out, WireGuardPeerStats{
			PublicKey:     pk,
			Remote:        remote,
			LastHandshake: hs,
			RxBytes:       rx,
			TxBytes:       tx,
			Online:        online,
		})
	}
	return out, nil
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}
