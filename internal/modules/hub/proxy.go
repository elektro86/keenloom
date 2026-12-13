package hub

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

// ProxyNode проксирует HTTP-запросы к веб-панели KeenLoom или Keenetic WebUI удалённого узла
// через туннельный IP узла (доступно только под валидной сессией Хаба).
func (h *apiHandlers) ProxyNode(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("id")
	targetKind := strings.ToLower(strings.TrimSpace(r.PathValue("target")))
	rest := r.PathValue("rest")

	cfg := h.mgr.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		writeError(w, http.StatusNotFound, ErrNotConfigured.Error(), "HUB_NOT_CONFIGURED")
		return
	}
	idx := findNodeIdx(cfg.Hub.Nodes, nodeID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, ErrNodeNotFound.Error(), "NODE_NOT_FOUND")
		return
	}
	node := cfg.Hub.Nodes[idx]
	if !node.Enabled {
		writeError(w, http.StatusForbidden, "узел выключен", "NODE_DISABLED")
		return
	}
	if node.Meta != nil && !node.Meta.RemoteAdmin {
		writeError(w, http.StatusForbidden, "удалённое администрирование отключено на этом узле", "REMOTE_ADMIN_DISABLED")
		return
	}

	var port int
	switch targetKind {
	case "keenloom":
		port = 9000
		if node.Meta != nil && node.Meta.KeenloomPort > 0 {
			port = node.Meta.KeenloomPort
		}
	case "ndms", "keenetic":
		port = 80
		if node.Meta != nil && node.Meta.NDMSHTTPPort > 0 {
			port = node.Meta.NDMSHTTPPort
		}
	default:
		writeError(w, http.StatusBadRequest, "неизвестная цель прокси (ожидается keenloom или ndms)", "INVALID_PROXY_TARGET")
		return
	}

	targetURL, err := url.Parse(fmt.Sprintf("http://%s:%d", node.TunnelIP, port))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), "PROXY_URL_ERROR")
		return
	}

	prefix := fmt.Sprintf("/api/modules/hub/nodes/%s/proxy/%s", nodeID, targetKind)
	rp := &httputil.ReverseProxy{
		FlushInterval: -1, // поддержка SSE-потоков удалённого keenloom
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   8 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		Director: func(req *http.Request) {
			req.URL.Scheme = targetURL.Scheme
			req.URL.Host = targetURL.Host
			req.Host = targetURL.Host
			if rest == "" {
				req.URL.Path = "/"
			} else if strings.HasPrefix(rest, "/") {
				req.URL.Path = rest
			} else {
				req.URL.Path = "/" + rest
			}
			req.URL.RawPath = ""
		},
		ModifyResponse: func(resp *http.Response) error {
			if loc := resp.Header.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, prefix) {
				resp.Header.Set("Location", prefix+loc)
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, perr error) {
			writeError(rw, http.StatusBadGateway, fmt.Sprintf("узел %s (%s:%d) недоступен: %v", node.Name, node.TunnelIP, port, perr), "PROXY_UNREACHABLE")
		},
	}

	rp.ServeHTTP(w, r)
}
