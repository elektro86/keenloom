package ndms

import (
	"context"
	"fmt"
	"net"
	"strings"
)

// UpdateConnectionLabels returns WAN and VPN labels keyed by Linux device name.
func (m *OpkgTunManager) UpdateConnectionLabels(ctx context.Context) map[string]string {
	ifaces, _ := m.ListInterfaces(ctx)
	return updateConnectionLabels(ifaces)
}

func updateConnectionLabels(ifaces map[string]map[string]any) map[string]string {
	labels := make(map[string]string, len(ifaces))
	for id, item := range ifaces {
		if item["global"] != true && item["defaultgw"] != true &&
			!strings.HasPrefix(id, "Wireguard") && !strings.HasPrefix(id, "OpkgTun") &&
			!strings.HasPrefix(id, "OpenVPN") {
			continue
		}
		label, _ := item["description"].(string)
		if label == "" {
			label = id
		}
		labels[canonicalKernelName(id)] = label
		for _, key := range []string{"system-name", "interface-name"} {
			if name, _ := item[key].(string); name != "" {
				labels[name] = label
			}
		}
	}
	return labels
}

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
