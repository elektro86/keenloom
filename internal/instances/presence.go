package instances

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nikpsov/keenloom/internal/engines"
	"github.com/nikpsov/keenloom/internal/engines/qwdtt"
)

const (
	presenceCacheTTL    = 2 * time.Second
	presencePollTimeout = 1500 * time.Millisecond
)

// UserPresence отражает текущий статус и счётчик трафика одного пользователя сервера.
type UserPresence struct {
	Online        bool  `json:"online"`
	ActiveDevices int   `json:"activeDevices"`
	DownBytes     int64 `json:"downBytes"`
	UpBytes       int64 `json:"upBytes"`
}

// ServerPresence агрегирует статус всех пользователей конкретного серверного инстанса.
type ServerPresence struct {
	Supported   bool                    `json:"supported"`
	OnlineUsers int                     `json:"onlineUsers"`
	Users       map[string]UserPresence `json:"users"`
}

type adminPasswordEntry struct {
	Password      string `json:"password"`
	ActiveDevices int    `json:"active_devices"`
	DownBytes     int64  `json:"down_bytes"`
	UpBytes       int64  `json:"up_bytes"`
}

type adminPasswordsResp struct {
	Passwords []adminPasswordEntry `json:"passwords"`
}

// ServersPresence on-demand опрашивает локальный Admin API всех запущенных серверов (MRTT и qWDTT)
// и возвращает статус онлайн/оффлайн и трафик по user.ID (без раскрытия паролей).
func (m *Manager) ServersPresence(ctx context.Context) map[string]ServerPresence {
	m.presenceMu.Lock()
	if m.presenceCache != nil && time.Since(m.presenceAt) < presenceCacheTTL {
		cp := clonePresenceMap(m.presenceCache)
		m.presenceMu.Unlock()
		return cp
	}
	m.presenceMu.Unlock()

	views := m.ListViews()
	out := make(map[string]ServerPresence)
	var outMu sync.Mutex
	var wg sync.WaitGroup

	for _, v := range views {
		if v.Role != engines.RoleServer || v.Runtime.State != "up" {
			continue
		}
		inst, ok := m.store.Get(v.ID)
		if !ok {
			continue
		}
		wg.Add(1)
		go func(inst engines.Instance) {
			defer wg.Done()
			p := m.pollServerPresence(ctx, inst)
			outMu.Lock()
			out[inst.ID] = p
			outMu.Unlock()
		}(inst)
	}
	wg.Wait()

	m.presenceMu.Lock()
	m.presenceCache = clonePresenceMap(out)
	m.presenceAt = time.Now()
	m.presenceMu.Unlock()
	return out
}

func (m *Manager) invalidatePresenceCache() {
	m.presenceMu.Lock()
	m.presenceCache = nil
	m.presenceAt = time.Time{}
	m.presenceMu.Unlock()
}

func clonePresenceMap(src map[string]ServerPresence) map[string]ServerPresence {
	dst := make(map[string]ServerPresence, len(src))
	for k, v := range src {
		usersCopy := make(map[string]UserPresence, len(v.Users))
		for uk, uv := range v.Users {
			usersCopy[uk] = uv
		}
		v.Users = usersCopy
		dst[k] = v
	}
	return dst
}

func (m *Manager) pollServerPresence(ctx context.Context, inst engines.Instance) ServerPresence {
	pollCtx, cancel := context.WithTimeout(ctx, presencePollTimeout)
	defer cancel()

	var (
		entries []adminPasswordEntry
		err     error
	)

	switch inst.Engine {
	case "mrtt":
		entries, err = m.pollMRTTAdminPasswords(pollCtx, inst)
	case "qwdtt":
		entries, err = m.pollQWDTTUnixPasswords(pollCtx, inst)
	default:
		return ServerPresence{Supported: false, Users: map[string]UserPresence{}}
	}
	if err != nil {
		return ServerPresence{Supported: false, Users: map[string]UserPresence{}}
	}

	return buildServerPresence(inst.Users, entries)
}

func buildServerPresence(users []engines.ServerUser, entries []adminPasswordEntry) ServerPresence {
	byPass := make(map[string]adminPasswordEntry, len(entries))
	for _, e := range entries {
		if e.Password != "" {
			byPass[e.Password] = e
		}
	}
	res := ServerPresence{
		Supported: true,
		Users:     make(map[string]UserPresence, len(users)),
	}
	for _, u := range users {
		e := byPass[u.Password]
		online := u.Enabled && e.ActiveDevices > 0
		if online {
			res.OnlineUsers++
		}
		res.Users[u.ID] = UserPresence{
			Online:        online,
			ActiveDevices: e.ActiveDevices,
			DownBytes:     e.DownBytes,
			UpBytes:       e.UpBytes,
		}
	}
	return res
}

func (m *Manager) pollMRTTAdminPasswords(ctx context.Context, inst engines.Instance) ([]adminPasswordEntry, error) {
	tokenPath := filepath.Join(m.stateDir, inst.ID, "admin.token")
	tokRaw, err := os.ReadFile(tokenPath)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(string(tokRaw))
	if token == "" {
		return nil, fmt.Errorf("empty admin token")
	}

	var cfg struct {
		BindPort int `json:"bindPort"`
	}
	_ = json.Unmarshal(inst.Config, &cfg)
	port := cfg.BindPort
	if port <= 0 {
		port = 56002
	}

	client := &http.Client{
		Timeout: presencePollTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // loopback self-signed cert
		},
	}
	url := fmt.Sprintf("https://127.0.0.1:%d/admin/passwords", port)
	return fetchAdminPasswords(ctx, client, url, token)
}

func (m *Manager) pollQWDTTUnixPasswords(ctx context.Context, inst engines.Instance) ([]adminPasswordEntry, error) {
	sockPath, tokenPath := qwdtt.AdminSocketPaths(m.paths.RunDir, inst.ID)
	if _, err := os.Stat(sockPath); err != nil {
		return nil, err
	}
	tokRaw, err := os.ReadFile(tokenPath)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(string(tokRaw))
	if token == "" {
		return nil, fmt.Errorf("empty qwdtt admin token")
	}

	dialer := &net.Dialer{Timeout: presencePollTimeout}
	client := &http.Client{
		Timeout: presencePollTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(dctx, "unix", sockPath)
			},
		},
	}
	return fetchAdminPasswords(ctx, client, "http://unix/admin/passwords", token)
}

func fetchAdminPasswords(ctx context.Context, client *http.Client, url, token string) ([]adminPasswordEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("admin api HTTP %d", resp.StatusCode)
	}
	var parsed adminPasswordsResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.Passwords, nil
}
