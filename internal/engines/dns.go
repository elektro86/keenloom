package engines

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	DNSModeAuto        = "auto"
	DNSModeCustom      = "custom"
	DNSModePassthrough = "passthrough"

	DefaultPassthroughDNS = "1.1.1.1"
	DefaultFallbackDNS    = "8.8.8.8"
)

// ResolvedServerDNS описывает нормализованные параметры DNS для серверного инстанса.
type ResolvedServerDNS struct {
	Mode       string // "auto" | "custom" | "passthrough"
	ClientDNS  string // IPv4 без порта, передаваемый в -dns сервера (RAWCONF / GETCONF)
	TargetAddr string // "IP:port" для DNAT :53 (в auto пусто — подставляется Bridge0 или gwIP)
	Intercept  bool   // включать ли DNAT :53 в 85-keenloom.sh
}

// GatewayIPFromSubnet возвращает IPv4-адрес шлюза из CIDR подсети (например "10.73.0.1/24" -> "10.73.0.1").
func GatewayIPFromSubnet(cidr string) string {
	raw := strings.TrimSpace(cidr)
	if raw == "" {
		return ""
	}
	ip, ipNet, err := net.ParseCIDR(raw)
	if err != nil {
		return ""
	}
	v4 := ip.To4()
	if v4 == nil {
		return ""
	}
	if !v4.Equal(ipNet.IP.To4()) {
		return v4.String()
	}
	gw := make(net.IP, 4)
	copy(gw, ipNet.IP.To4())
	gw[3]++
	return gw.String()
}

// ParseDNSAddress разбирает адрес DNS в формате "IPv4" или "IPv4:port".
func ParseDNSAddress(raw string) (ip string, port int, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, false
	}
	// Берём первый адрес, если передан список через запятую.
	if idx := strings.IndexByte(raw, ','); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	host := raw
	port = 53
	if strings.Contains(raw, ":") {
		h, pStr, err := net.SplitHostPort(raw)
		if err != nil {
			return "", 0, false
		}
		p, err := strconv.Atoi(strings.TrimSpace(pStr))
		if err != nil || p < 1 || p > 65535 {
			return "", 0, false
		}
		host = strings.TrimSpace(h)
		port = p
	}
	parsed := net.ParseIP(host).To4()
	if parsed == nil || parsed.IsUnspecified() || parsed.IsMulticast() {
		return "", 0, false
	}
	return parsed.String(), port, true
}

// NormalizeServerDNS нормализует конфигурацию DNS сервера с сохранением обратной совместимости:
// старые конфиги без dnsMode (с пустым dns или дефолтным "8.8.8.8") переводятся в auto.
func NormalizeServerDNS(mode, rawDNS string, intercept *bool, subnet string) ResolvedServerDNS {
	m := strings.ToLower(strings.TrimSpace(mode))
	raw := strings.TrimSpace(rawDNS)
	gwIP := GatewayIPFromSubnet(subnet)

	switch m {
	case DNSModeAuto, DNSModeCustom, DNSModePassthrough:
		// explicit mode
	default:
		// Обратная совместимость: если раньше был вписан нестандартный DNS — считаем custom, иначе auto.
		if raw != "" && raw != DefaultFallbackDNS {
			if _, _, ok := ParseDNSAddress(raw); ok {
				m = DNSModeCustom
			} else {
				m = DNSModeAuto
			}
		} else {
			m = DNSModeAuto
		}
	}

	switch m {
	case DNSModePassthrough:
		clientDNS := DefaultPassthroughDNS
		if ip, _, ok := ParseDNSAddress(raw); ok && ip != "127.0.0.1" {
			clientDNS = ip
		}
		return ResolvedServerDNS{
			Mode:       DNSModePassthrough,
			ClientDNS:  clientDNS,
			TargetAddr: "",
			Intercept:  false,
		}

	case DNSModeCustom:
		ip, port, ok := ParseDNSAddress(raw)
		if !ok {
			// Fallback на auto, если адрес пустой или невалидный.
			clientDNS := gwIP
			if clientDNS == "" {
				clientDNS = DefaultFallbackDNS
			}
			return ResolvedServerDNS{
				Mode:       DNSModeAuto,
				ClientDNS:  clientDNS,
				TargetAddr: "",
				Intercept:  true,
			}
		}
		doIntercept := true
		if intercept != nil {
			doIntercept = *intercept
		}
		clientDNS := ip
		// Нельзя выдавать клиенту 127.0.0.1 или нестандартный порт (протокол принимает только IP:53):
		// отдаём шлюз туннеля, а PREROUTING DNAT на роутере доставит пакет на ip:port.
		if ip == "127.0.0.1" || port != 53 {
			if gwIP != "" {
				clientDNS = gwIP
			} else {
				clientDNS = DefaultFallbackDNS
			}
		}
		target := ""
		if doIntercept {
			target = fmt.Sprintf("%s:%d", ip, port)
		}
		return ResolvedServerDNS{
			Mode:       DNSModeCustom,
			ClientDNS:  clientDNS,
			TargetAddr: target,
			Intercept:  doIntercept,
		}

	default: // DNSModeAuto
		// Выдаём клиенту шлюз туннеля (например 10.73.0.1), чтобы запрос гарантированно шёл в туннель
		// даже если клиент подключён к чужому Wi-Fi с подсетью 192.168.1.0/24;
		// на роутере DNAT :53 перенаправит пакет в Bridge0 (192.168.1.1:53) или gwIP:53.
		clientDNS := gwIP
		if clientDNS == "" {
			clientDNS = DefaultFallbackDNS
		}
		return ResolvedServerDNS{
			Mode:       DNSModeAuto,
			ClientDNS:  clientDNS,
			TargetAddr: "",
			Intercept:  true,
		}
	}
}
