package ndms

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
)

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
