package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
	"github.com/nikpsov/keenloom/internal/engines"
	"github.com/nikpsov/keenloom/internal/ndms"
	"github.com/nikpsov/keenloom/internal/netctrl"
	klruntime "github.com/nikpsov/keenloom/internal/runtime"
)

const (
	DefaultHubVKTurnUDPPort  = 56100
	DefaultHubVKTurnRawPort  = 56103
	DefaultHubVKTurnBindPort = 56102
	DefaultHubVKTurnSubnet   = "10.189.0.1/24"
)

type hubRoutesFile struct {
	Peers map[string]hubRoutePeer `json:"peers"`
}

type hubRoutePeer struct {
	NodeID   string   `json:"node_id"`
	Name     string   `json:"name"`
	StaticIP string   `json:"static_ip"`
	Routes   []string `json:"routes,omitempty"`
}

type vkTurnRuntime struct {
	proc  *klruntime.ManagedProcess
	fdSrv *netctrl.FDPassServer
	rlog  *klruntime.RingLog
	role  string
	name  string
}

func (r *vkTurnRuntime) stop() {
	if r == nil {
		return
	}
	if r.proc != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		r.proc.Stop(ctx)
	}
	if r.fdSrv != nil {
		r.fdSrv.Close()
	}
	if r.rlog != nil {
		r.rlog.Close()
	}
}

func (r *vkTurnRuntime) pid() int {
	if r == nil || r.proc == nil {
		return 0
	}
	return r.proc.PID()
}

func (m *Manager) stopVKTurnLocked() {
	if m.vkRuntime != nil {
		m.vkRuntime.stop()
		m.vkRuntime = nil
	}
}

// syncHubVKTurn запускает или перезапускает серверный процесс qwdtt/mrtt для Хаба.
func (m *Manager) syncHubVKTurn(ctx context.Context, hubCfg *HubConfig) (netctrl.HubFirewallRule, error) {
	vt := hubCfg.VKTurn
	if vt == nil || !vt.Enabled {
		m.mu.Lock()
		m.stopVKTurnLocked()
		m.mu.Unlock()
		return netctrl.HubFirewallRule{}, nil
	}
	if m.pctx.Cores == nil {
		return netctrl.HubFirewallRule{}, errors.New("менеджер ядер не инициализирован")
	}

	engine := normalizeVKTurnEngine(vt.Engine)
	vt.Engine = engine
	binName := engine + "-server"
	if !m.pctx.Cores.HasBinary(engine, binName) {
		return netctrl.HubFirewallRule{}, fmt.Errorf("не установлено ядро %s (%s) — установите его в «Настройки → Компоненты»", engine, binName)
	}

	subnet := strings.TrimSpace(vt.Subnet)
	if subnet == "" {
		if hubCfg.WG != nil && hubCfg.WG.Enabled {
			subnet = DefaultHubVKTurnSubnet
		} else {
			subnet = hubCfg.HubSubnet
		}
		vt.Subnet = subnet
	}
	ip, mask, err := ndms.CIDRToIPMask(subnet)
	if err != nil {
		return netctrl.HubFirewallRule{}, fmt.Errorf("некорректная подсеть VK TURN Хаба: %w", err)
	}

	if vt.UDPPort <= 0 {
		vt.UDPPort = DefaultHubVKTurnUDPPort
	}
	if engine == TransportQWDTT && vt.RawPort <= 0 {
		vt.RawPort = vt.UDPPort + 3
	}
	if engine == TransportMRTT && vt.BindPort <= 0 {
		vt.BindPort = vt.UDPPort + 2
	}

	// Выделяем OpkgTun, если ещё не назначен.
	if vt.NDMSIface == "" && m.pctx.OpkgTun != nil {
		iface, err := m.pctx.OpkgTun.AllocateFree(ctx, m.pctx.Cores.Arch(), nil)
		if err != nil {
			return netctrl.HubFirewallRule{}, err
		}
		vt.NDMSIface = iface
		vt.KernelIface = ndms.OpkgTunKernelName(iface)
	}
	if vt.KernelIface == "" && vt.NDMSIface != "" {
		vt.KernelIface = ndms.OpkgTunKernelName(vt.NDMSIface)
	}

	if m.pctx.OpkgTun != nil && vt.NDMSIface != "" {
		mtu := 1280
		if engine == TransportMRTT {
			mtu = 1300
		}
		_ = m.pctx.OpkgTun.EnsureUp(ctx, ndms.OpkgTunSpec{
			Name:        vt.NDMSIface,
			Description: "kl-hub // " + hubCfg.Name,
			IP:          ip,
			Mask:        mask,
			MTU:         mtu,
			Public:      false,
			PermitAll:   true,
			EnableNAT:   false,
		})
	}

	// Собираем список активных узлов для этого транспорта.
	var activeNodes []HubNode
	for _, n := range hubCfg.Nodes {
		if n.Enabled && n.Transport == engine {
			activeNodes = append(activeNodes, n)
		}
	}

	vtStateDir := filepath.Join(m.stateDir, "vkturn-"+engine)
	if err := os.MkdirAll(vtStateDir, 0o700); err != nil {
		return netctrl.HubFirewallRule{}, err
	}

	// Записываем passwords.json и hub-routes.json (статический IP + iroute/AllowedIPs).
	routesPath := filepath.Join(vtStateDir, "hub-routes.json")
	if err := writeHubVKTurnFiles(vtStateDir, routesPath, engine, activeNodes); err != nil {
		return netctrl.HubFirewallRule{}, err
	}

	// Синхронизируем статические маршруты в NDMS для узлов VK TURN.
	if m.pctx.OpkgTun != nil && vt.NDMSIface != "" {
		desired := collectHubRoutesForTransport(hubCfg, engine)
		prev := hubCfg.AppliedRoutes[vt.NDMSIface]
		if err := m.pctx.OpkgTun.SyncRoutes(ctx, vt.NDMSIface, desired, prev); err != nil {
			log.Printf("[hub] SyncRoutes(%s): %v", vt.NDMSIface, err)
		}
		hubCfg.AppliedRoutes[vt.NDMSIface] = desired
	}

	var extraUDP []int
	var tcpPort int
	if engine == TransportQWDTT {
		extraUDP = []int{vt.RawPort}
	} else {
		tcpPort = vt.BindPort
	}
	fwRule := buildHubFirewallRule(hubCfg, "vkturn", vt.KernelIface, vt.UDPPort, extraUDP, tcpPort, engine)

	// Серверные ядра qwdtt/mrtt требуют минимум 1 активного пользователя.
	if len(activeNodes) == 0 {
		m.mu.Lock()
		m.stopVKTurnLocked()
		m.mu.Unlock()
		return fwRule, nil
	}

	binPath := m.pctx.Cores.BinaryPath(engine, binName)
	var args []string
	if engine == TransportQWDTT {
		args = []string{
			"-no-nat",
			"-raw-only",
			"-listen", fmt.Sprintf("0.0.0.0:%d", vt.UDPPort),
			"-listen-raw", fmt.Sprintf("0.0.0.0:%d", vt.RawPort),
			"-raw-iface", vt.KernelIface,
			"-tun-addr", subnet,
			"-config-dir", vtStateDir,
			"-dns", ip,
		}
	} else {
		certPath, keyPath, _, err := EnsureHubTLS(m.stateDir, ip)
		if err != nil {
			return fwRule, err
		}
		tokPath := filepath.Join(vtStateDir, "admin.token")
		if _, err := os.Stat(tokPath); errors.Is(err, os.ErrNotExist) {
			_ = config.WriteFileAtomic(tokPath, []byte(randomHex(16)+"\n"), 0o600)
		}
		args = []string{
			"-no-nat",
			"-listen", fmt.Sprintf("0.0.0.0:%d", vt.UDPPort),
			"-admin-listen", fmt.Sprintf("0.0.0.0:%d", vt.BindPort),
			"-admin-cert", certPath,
			"-admin-key", keyPath,
			"-admin-token-file", tokPath,
			"-config-dir", vtStateDir,
			"-iface", vt.KernelIface,
			"-tun-addr", subnet,
			"-dns", ip,
		}
	}

	spec := klruntime.ProcessSpec{
		ID:      "hub-srv-" + engine,
		Binary:  binPath,
		Args:    args,
		WorkDir: vtStateDir,
		Env:     []string{"KEENLOOM_HUB_ROUTES=" + routesPath},
	}

	m.mu.Lock()
	m.stopVKTurnLocked()
	rlog := klruntime.NewRingLog(filepath.Join(m.pctx.Paths.LogsDir(), "hub-vkturn.log"), klruntime.DefaultRingLogCap, nil)
	proc := klruntime.NewManagedProcess(spec, rlog)
	if err := proc.Start(); err != nil {
		rlog.Close()
		m.mu.Unlock()
		return fwRule, fmt.Errorf("запуск %s для Хаба: %w", binName, err)
	}
	m.vkRuntime = &vkTurnRuntime{
		proc: proc,
		rlog: rlog,
		role: RoleHub,
		name: fmt.Sprintf("Хаб (%s)", strings.ToUpper(engine)),
	}
	m.mu.Unlock()
	return fwRule, nil
}

// startSpokeVKTurn запускает клиентский процесс qwdtt/mrtt на узле (Spoke) в режиме VK Teams.
func (m *Manager) startSpokeVKTurn(ctx context.Context, sp *SpokeConfig) error {
	if m.pctx.Cores == nil {
		return errors.New("менеджер ядер не инициализирован")
	}
	if sp.VKTurn == nil || sp.VKTurn.Password == "" {
		return errors.New("в приглашении отсутствуют параметры VK TURN")
	}
	engine := normalizeVKTurnEngine(sp.Transport)
	binName := engine + "-client"
	if !m.pctx.Cores.HasBinary(engine, binName) {
		return fmt.Errorf("не установлено ядро %s (%s) — установите его в «Настройки → Компоненты»", engine, binName)
	}

	if sp.NDMSIface == "" && m.pctx.OpkgTun != nil {
		iface, err := m.pctx.OpkgTun.AllocateFree(ctx, m.pctx.Cores.Arch(), nil)
		if err != nil {
			return err
		}
		sp.NDMSIface = iface
		sp.KernelIface = ndms.OpkgTunKernelName(iface)
	}
	if sp.KernelIface == "" && sp.NDMSIface != "" {
		sp.KernelIface = ndms.OpkgTunKernelName(sp.NDMSIface)
	}

	if m.pctx.OpkgTun != nil && sp.NDMSIface != "" {
		if err := m.pctx.OpkgTun.EnsureCreated(ctx, sp.NDMSIface); err != nil {
			log.Printf("[hub] EnsureCreated(%s): %v", sp.NDMSIface, err)
		}
	}

	sockPath := filepath.Join(m.pctx.Paths.SocketsDir(), "tun-hub-spoke.sock")
	var fdSrv *netctrl.FDPassServer
	if sp.KernelIface != "" {
		if tunFile, err := netctrl.OpenTUN(sp.KernelIface); err == nil {
			if srv, ferr := netctrl.StartFDPassServer(sockPath, tunFile); ferr == nil {
				fdSrv = srv
			} else {
				_ = tunFile.Close()
			}
		}
	}

	workers := sp.VKTurn.Workers
	if workers <= 0 {
		workers = engines.DefaultWorkers(m.pctx.Cores.Arch())
	}
	targetPort := sp.Port
	if engine == TransportQWDTT && sp.VKTurn.RawPort > 0 {
		targetPort = sp.VKTurn.RawPort
	}
	cachePath := filepath.Join(m.pctx.Paths.RunDir, "hub-teams-creds.json")
	devID := "kl-hub-spoke"
	if host, err := os.Hostname(); err == nil && host != "" {
		devID = "kl-hub-" + host
	}

	args := []string{
		"-mode", "rawtun",
		"-peer", fmt.Sprintf("%s:%d", sp.HubHost, targetPort),
		"-password", sp.VKTurn.Password,
		"-device-id", devID,
		"-n", strconv.Itoa(workers),
		"-tun-fd-sock", sockPath,
		"-vk-auth", "teams",
		"-teams-cache", cachePath,
	}

	var rawConf engines.RawConfTracker
	spec := klruntime.ProcessSpec{
		ID:     "hub-spoke-" + engine,
		Binary: m.pctx.Cores.BinaryPath(engine, binName),
		Args:   args,
		OnLine: func(line string, _ io.Writer) {
			if ip, _, mtu, ok := rawConf.Feed("hub-spoke", line, 1280); ok && sp.NDMSIface != "" && m.pctx.OpkgTun != nil {
				if mtu <= 0 {
					mtu = 1280
				}
				_ = m.pctx.OpkgTun.EnsureUp(context.Background(), ndms.OpkgTunSpec{
					Name:        sp.NDMSIface,
					Description: "kl-hub // " + sp.HubName,
					IP:          ip,
					Mask:        "255.255.255.255",
					MTU:         mtu,
					Public:      false,
					IPGlobal:    false,
					PermitAll:   true,
					EnableNAT:   false,
				})
			}
		},
	}

	m.mu.Lock()
	m.stopVKTurnLocked()
	rlog := klruntime.NewRingLog(filepath.Join(m.pctx.Paths.LogsDir(), "hub-spoke.log"), klruntime.DefaultRingLogCap, nil)
	proc := klruntime.NewManagedProcess(spec, rlog)
	if err := proc.Start(); err != nil {
		rlog.Close()
		if fdSrv != nil {
			fdSrv.Close()
		}
		m.mu.Unlock()
		return fmt.Errorf("запуск %s для узла Хаба: %w", binName, err)
	}
	m.vkRuntime = &vkTurnRuntime{
		proc:  proc,
		fdSrv: fdSrv,
		rlog:  rlog,
		role:  RoleSpoke,
		name:  fmt.Sprintf("Узел Хаба (%s)", strings.ToUpper(engine)),
	}
	m.mu.Unlock()
	return nil
}

func writeHubVKTurnFiles(stateDir, routesPath, engine string, nodes []HubNode) error {
	routes := hubRoutesFile{Peers: map[string]hubRoutePeer{}}
	if engine == TransportQWDTT {
		db := make(map[string]map[string]any, len(nodes))
		for _, n := range nodes {
			if n.Password == "" {
				continue
			}
			subs := effectiveNodeSubnets(n)
			db[n.Password] = map[string]any{
				"label":          n.Name,
				"max_devices":    1,
				"is_deactivated": false,
				"static_ip":      n.TunnelIP,
				"routes":         subs,
			}
			routes.Peers[n.Password] = hubRoutePeer{
				NodeID:   n.ID,
				Name:     n.Name,
				StaticIP: n.TunnelIP,
				Routes:   subs,
			}
		}
		raw, err := json.MarshalIndent(db, "", "  ")
		if err != nil {
			return err
		}
		if err := config.WriteFileAtomic(filepath.Join(stateDir, "passwords.json"), append(raw, '\n'), 0o600); err != nil {
			return err
		}
	} else {
		db := map[string]any{
			"passwords": map[string]any{},
			"devices":   map[string]any{},
		}
		pwds := db["passwords"].(map[string]any)
		for _, n := range nodes {
			if n.Password == "" {
				continue
			}
			subs := effectiveNodeSubnets(n)
			pwds[n.Password] = map[string]any{
				"label":          n.Name,
				"max_devices":    1,
				"is_deactivated": false,
				"static_ip":      n.TunnelIP,
				"routes":         subs,
			}
			routes.Peers[n.Password] = hubRoutePeer{
				NodeID:   n.ID,
				Name:     n.Name,
				StaticIP: n.TunnelIP,
				Routes:   subs,
			}
		}
		raw, err := json.MarshalIndent(db, "", "  ")
		if err != nil {
			return err
		}
		if err := config.WriteFileAtomic(filepath.Join(stateDir, "passwords.json"), append(raw, '\n'), 0o600); err != nil {
			return err
		}
	}

	rawRoutes, err := json.MarshalIndent(routes, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(routesPath, append(rawRoutes, '\n'), 0o600)
}

func normalizeVKTurnEngine(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), TransportMRTT) {
		return TransportMRTT
	}
	return TransportQWDTT
}
