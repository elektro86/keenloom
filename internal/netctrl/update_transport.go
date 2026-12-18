package netctrl

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/exitreg"
	"github.com/nikpsov/keenloom/internal/updateproxy"
)

// UpdateTransport routes the HTTP clients used by the package and core updaters.
type UpdateTransport struct {
	Settings *config.SettingsStore
	Exits    *exitreg.Registry
	Proxies  updateproxy.Registry
}

func (t UpdateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cfg := t.Settings.Get()
	if cfg.UpdateConnection == "" {
		return http.DefaultTransport.RoundTrip(req)
	}
	kind, name, _ := strings.Cut(cfg.UpdateConnection, ":")
	if kind == "proxy" || kind == "provider" {
		var endpoint *url.URL
		var err error
		if kind == "provider" {
			endpoint, err = t.Proxies.Resolve(name)
		} else {
			endpoint, err = updateproxy.ParseEndpoint(name)
		}
		if err != nil {
			return nil, err
		}
		tr := &http.Transport{
			Proxy:               http.ProxyURL(endpoint),
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: 10 * time.Second,
			DialContext:         (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		}
		return tr.RoundTrip(req)
	}
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("выбор интерфейса для обновлений доступен только на Linux")
	}

	if kind == "exit" {
		exit, ok := t.Exits.Get(name)
		if !ok || exit.State != "up" || exit.KernelIface == "" {
			return nil, fmt.Errorf("туннель Keenloom %s недоступен", name)
		}
		name = exit.KernelIface
	}
	iface, err := net.InterfaceByName(name)
	if err != nil || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
		return nil, fmt.Errorf("интерфейс %s недоступен для обновлений", name)
	}

	dns := cfg.UpdateDNS
	if dns == "" {
		dns = config.DefaultUpdateDNS
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, Control: bindUpdateSocket(name)}
	dnsDialer := net.Dialer{Timeout: 5 * time.Second, Control: dialer.Control}
	dialer.Resolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dnsDialer.DialContext(ctx, network, net.JoinHostPort(dns, "53"))
		},
	}
	// Each request resolves the selected exit again, including GitHub redirects.
	// A connection from a previous interface or tunnel session cannot be reused.
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("запрос через %s (DNS %s): %w", name, dns, err)
	}
	return resp, nil
}
