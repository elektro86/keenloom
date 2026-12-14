package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/ndms"
	"github.com/nikpsov/keenloom/internal/netctrl"
	"github.com/nikpsov/keenloom/internal/version"
)

func (h *SystemHandlers) Policies(w http.ResponseWriter, r *http.Request) {
	if h.opkgTun == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"policies": []ndms.PolicyInfo{},
			"wans":     []ndms.WANInfo{},
		})
		return
	}
	policies, err := h.opkgTun.ListPolicies(r.Context())
	if err != nil {
		policies = []ndms.PolicyInfo{}
	}
	wans, err := h.opkgTun.ListWANs(r.Context())
	if err != nil {
		wans = []ndms.WANInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policies": policies,
		"wans":     wans,
	})
}

type externalHostCandidate struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Source string `json:"source"` // "wan" | "keendns" | "public"
}

func isTunnelIfaceID(id string) bool {
	low := strings.ToLower(id)
	for _, prefix := range []string{"opkgtun", "wireguard", "openvpn", "sstp", "ipsec", "l2tp", "pptp"} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}
	return false
}

func fetchPublicIP(ctx context.Context) string {
	client := &http.Client{Timeout: 3 * time.Second}
	for _, u := range []string{"https://api.ipify.org", "https://ifconfig.me/ip", "https://icanhazip.com"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "keenloom/"+version.Version)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			continue
		}
		ip := strings.TrimSpace(string(body))
		if net.ParseIP(ip) != nil && net.ParseIP(ip).To4() != nil {
			return ip
		}
	}
	return ""
}

// ExternalHost определяет внешний IP роутера (WAN RCI + внешний fallback) и KeenDNS-домен.
func (h *SystemHandlers) ExternalHost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var wanIP, keenDNS string

	if h.opkgTun != nil {
		if wans, err := h.opkgTun.ListWANs(ctx); err == nil {
			// Сначала ищем подключённый физический WAN с белым IP (приоритет defaultgw).
			for _, pass := range []int{0, 1, 2} {
				for _, wn := range wans {
					if !wn.Connected || wn.Address == "" || isTunnelIfaceID(wn.ID) {
						continue
					}
					if pass == 0 && wn.DefaultGW && netctrl.IsPublicIPv4(wn.Address) {
						wanIP = wn.Address
						break
					}
					if pass == 1 && netctrl.IsPublicIPv4(wn.Address) {
						wanIP = wn.Address
						break
					}
					if pass == 2 && wn.DefaultGW {
						wanIP = wn.Address
						break
					}
				}
				if wanIP != "" {
					break
				}
			}
			// Если не нашли с defaultgw — берём любой подключённый физический WAN.
			if wanIP == "" {
				for _, wn := range wans {
					if wn.Connected && wn.Address != "" && !isTunnelIfaceID(wn.ID) {
						wanIP = wn.Address
						break
					}
				}
			}
		}
		keenDNS = h.opkgTun.GetKeenDNS(ctx)
	}

	publicIP := wanIP
	behindNAT := false
	if wanIP == "" || !netctrl.IsPublicIPv4(wanIP) {
		if wanIP != "" {
			behindNAT = true
		}
		if ext := fetchPublicIP(ctx); ext != "" {
			publicIP = ext
			if wanIP != "" && wanIP != ext {
				behindNAT = true
			}
		}
	}

	var candidates []externalHostCandidate
	seen := map[string]bool{}
	addCand := func(val, label, src string) {
		val = strings.TrimSpace(val)
		if val == "" || seen[val] {
			return
		}
		seen[val] = true
		candidates = append(candidates, externalHostCandidate{Value: val, Label: label, Source: src})
	}

	if wanIP != "" && netctrl.IsPublicIPv4(wanIP) {
		addCand(wanIP, "Белый WAN IP", "wan")
	}
	if keenDNS != "" {
		addCand(keenDNS, "KeenDNS / Netcraze", "keendns")
	}
	if publicIP != "" && netctrl.IsPublicIPv4(publicIP) {
		addCand(publicIP, "Внешний IP (интернет)", "public")
	}

	recommended := ""
	if len(candidates) > 0 {
		recommended = candidates[0].Value
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"recommended": recommended,
		"wanIp":       wanIP,
		"publicIp":    publicIP,
		"keendns":     keenDNS,
		"behindNat":   behindNAT,
		"candidates":  candidates,
	})
}

// DNSInfo возвращает сведения о домашнем DNS роутера (Bridge0, opkg dns-override, локальные слушатели).
func (h *SystemHandlers) DNSInfo(w http.ResponseWriter, r *http.Request) {
	if h.opkgTun == nil {
		writeJSON(w, http.StatusOK, ndms.RouterDNSInfo{})
		return
	}
	writeJSON(w, http.StatusOK, h.opkgTun.DetectRouterDNS(r.Context()))
}
