package ndms

import (
	"context"
	"strings"
)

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
