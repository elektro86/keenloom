package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nikpsov/keenloom/internal/components"
	"github.com/nikpsov/keenloom/internal/exitreg"
	"github.com/nikpsov/keenloom/internal/ndms"
	"github.com/nikpsov/keenloom/internal/netctrl"
	klruntime "github.com/nikpsov/keenloom/internal/runtime"
	"github.com/nikpsov/keenloom/internal/version"
)

var (
	ErrNotConfigured = errors.New("компонент «Хаб» ещё не настроен")
	ErrNodeNotFound  = errors.New("узел не найден")
)

type Manager struct {
	mu       sync.Mutex
	pctx     components.PlatformContext
	store    *Store
	stateDir string

	ctrlSrv          *controlServer
	spokeCancel      context.CancelFunc
	rlog             *klruntime.RingLog
	lastSpokeCheckin time.Time
	lastSpokeErr     string

	cachedLANSubnets []ndms.IfaceSubnet
	cachedLANAt      time.Time
	cachedHTTPPort   int
	cachedHTTPPortAt time.Time
}

func NewManager(pctx components.PlatformContext, store *Store, stateDir string) *Manager {
	var rlog *klruntime.RingLog
	if pctx.Paths.RunDir != "" {
		rlog = klruntime.NewRingLog(filepath.Join(pctx.Paths.LogsDir(), "hub.log"), 256*1024, nil)
	}
	return &Manager{
		pctx:     pctx,
		store:    store,
		stateDir: stateDir,
		rlog:     rlog,
	}
}

func (m *Manager) logf(format string, args ...any) {
	msg := fmt.Sprintf("[hub] "+format, args...)
	log.Print(msg)
	if m.rlog != nil {
		m.rlog.Append(msg)
	}
}

func (m *Manager) Logs(tail int) []string {
	if m.rlog == nil {
		return nil
	}
	return m.rlog.Tail(tail)
}

func (m *Manager) Start(ctx context.Context) error {
	cfg := m.store.Get()
	switch cfg.Role {
	case RoleHub:
		if cfg.Hub != nil {
			return m.applyHubRuntime(ctx)
		}
	case RoleSpoke:
		if cfg.Spoke != nil {
			return m.applySpokeRuntime(ctx)
		}
	}
	return nil
}

func (m *Manager) Stop(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role == RoleSpoke && cfg.Spoke != nil && cfg.Spoke.IsEnabled() {
		m.sendSpokeGoodbyeBestEffort(ctx, cfg.Spoke)
	}

	m.mu.Lock()
	if m.spokeCancel != nil {
		m.spokeCancel()
		m.spokeCancel = nil
	}
	if m.ctrlSrv != nil {
		m.ctrlSrv.Close()
		m.ctrlSrv = nil
	}
	m.mu.Unlock()

	if m.pctx.OpkgTun != nil {
		if cfg.Role == RoleHub && cfg.Hub != nil && cfg.Hub.WG != nil && cfg.Hub.WG.NDMSIface != "" {
			_ = m.pctx.OpkgTun.SyncRoutes(ctx, cfg.Hub.WG.NDMSIface, nil, cfg.Hub.AppliedRoutes[cfg.Hub.WG.NDMSIface])
			_ = m.pctx.OpkgTun.SetWireGuardDown(ctx, cfg.Hub.WG.NDMSIface)
		}
		if cfg.Role == RoleSpoke && cfg.Spoke != nil {
			if cfg.Spoke.ViaExitIface != "" && cfg.Spoke.ViaEndpointRoute != "" {
				_ = m.pctx.OpkgTun.RemoveRoute(ctx, cfg.Spoke.ViaEndpointRoute, cfg.Spoke.ViaExitIface)
			}
			if cfg.Spoke.NDMSIface != "" {
				_ = m.pctx.OpkgTun.SyncRoutes(ctx, cfg.Spoke.NDMSIface, nil, cfg.Spoke.AppliedRoutes)
				_ = m.pctx.OpkgTun.SetWireGuardDown(ctx, cfg.Spoke.NDMSIface)
			}
		}
	}

	if m.pctx.Firewall != nil {
		_ = m.pctx.Firewall.ClearOwner(ModuleID)
	}
	return nil
}

func (m *Manager) PurgeAll(ctx context.Context) {
	cfg := m.store.Get()
	_ = m.Stop(ctx)
	if m.pctx.OpkgTun != nil {
		if cfg.Hub != nil {
			if cfg.Hub.WG != nil && cfg.Hub.WG.NDMSIface != "" {
				_ = m.pctx.OpkgTun.SyncRoutes(ctx, cfg.Hub.WG.NDMSIface, nil, cfg.Hub.AppliedRoutes[cfg.Hub.WG.NDMSIface])
				_ = m.pctx.OpkgTun.SafeDeleteWireGuard(ctx, cfg.Hub.WG.NDMSIface)
			}
		}
		if cfg.Spoke != nil {
			if cfg.Spoke.ViaExitIface != "" && cfg.Spoke.ViaEndpointRoute != "" {
				_ = m.pctx.OpkgTun.RemoveRoute(ctx, cfg.Spoke.ViaEndpointRoute, cfg.Spoke.ViaExitIface)
			}
			if cfg.Spoke.NDMSIface != "" {
				_ = m.pctx.OpkgTun.SyncRoutes(ctx, cfg.Spoke.NDMSIface, nil, cfg.Spoke.AppliedRoutes)
				_ = m.pctx.OpkgTun.SafeDeleteWireGuard(ctx, cfg.Spoke.NDMSIface)
			}
		}
	}
	_ = m.store.Reset()
}

// --- Создание / обновление / удаление Хаба ---

type CreateHubRequest struct {
	Name               string             `json:"name"`
	ExternalHost       string             `json:"externalHost"`
	HubSubnet          string             `json:"hubSubnet,omitempty"`
	ControlPort        int                `json:"controlPort,omitempty"`
	LocalSubnets       []string           `json:"localSubnets,omitempty"`
	AutoApproveSubnets *bool              `json:"autoApproveSubnets,omitempty"`
	AllowSpokeToSpoke  bool               `json:"allowSpokeToSpoke"`
	WGListenPort       int                `json:"wgListenPort,omitempty"`
	EnableASC          bool               `json:"enableAsc"`
	WGASC              *ndms.WireGuardASC `json:"wgAsc,omitempty"`
}

func (m *Manager) CreateHub(ctx context.Context, req CreateHubRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Основной хаб"
	}
	host := strings.TrimSpace(req.ExternalHost)
	if host == "" {
		return errors.New("укажите внешний хост (IP или KeenDNS / Netcraze) для Хаба")
	}
	if m.pctx.OpkgTun != nil && !m.pctx.OpkgTun.HasWireGuardComponent(ctx) {
		return errors.New("в прошивке KeeneticOS не установлен системный компонент «WireGuard VPN» — установите его в веб-интерфейсе Keenetic")
	}

	subnet := strings.TrimSpace(req.HubSubnet)
	if subnet == "" {
		subnet = DefaultHubSubnet
	}
	if _, _, err := ndms.CIDRToIPMask(subnet); err != nil {
		return fmt.Errorf("некорректная подсеть туннеля: %w", err)
	}
	ctrlPort := req.ControlPort
	if ctrlPort <= 0 {
		ctrlPort = pickFreeTCPPort(DefaultControlPort)
	}
	autoApprove := true
	if req.AutoApproveSubnets != nil {
		autoApprove = *req.AutoApproveSubnets
	}

	priv, pub, err := GenerateWGKeyPair()
	if err != nil {
		return fmt.Errorf("генерация ключей WireGuard: %w", err)
	}
	wgPort := req.WGListenPort
	if wgPort <= 0 {
		wgPort = pickFreeUDPPort(DefaultWGPort)
	}
	var ndmsIface, kernelIface string
	if m.pctx.OpkgTun != nil {
		iface, err := m.pctx.OpkgTun.AllocateFreeWireGuard(ctx, nil)
		if err != nil {
			return err
		}
		ndmsIface = iface
		kernelIface = m.pctx.OpkgTun.ResolveKernelName(ctx, iface)
	}
	ascCfg := req.WGASC
	if req.EnableASC && !ascCfg.IsSet() {
		ascCfg = generateDefaultASC()
	}
	ascEn := req.EnableASC
	wgCfg := &HubWGConfig{
		Enabled:     true,
		NDMSIface:   ndmsIface,
		KernelIface: kernelIface,
		ListenPort:  wgPort,
		PrivateKey:  priv,
		PublicKey:   pub,
		ASCEnabled:  &ascEn,
		ASC:         ascCfg,
	}

	// Очищаем старую конфигурацию, если была.
	m.PurgeAll(ctx)

	cfg := Config{
		Role: RoleHub,
		Hub: &HubConfig{
			Name:               name,
			ExternalHost:       host,
			HubSubnet:          subnet,
			ControlPort:        ctrlPort,
			LocalSubnets:       normalizeCIDRList(req.LocalSubnets),
			AutoApproveSubnets: autoApprove,
			AllowSpokeToSpoke:  req.AllowSpokeToSpoke,
			WG:                 wgCfg,
			AppliedRoutes:      map[string][]string{},
		},
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return err
	}
	m.publish("hub.updated", map[string]any{"role": RoleHub})
	return nil
}

type UpdateHubRequest struct {
	Name               *string            `json:"name,omitempty"`
	ExternalHost       *string            `json:"externalHost,omitempty"`
	LocalSubnets       []string           `json:"localSubnets,omitempty"`
	HasLocalSubnets    bool               `json:"hasLocalSubnets,omitempty"`
	AutoApproveSubnets *bool              `json:"autoApproveSubnets,omitempty"`
	AllowSpokeToSpoke  *bool              `json:"allowSpokeToSpoke,omitempty"`
	WGListenPort       *int               `json:"wgListenPort,omitempty"`
	EnableASC          *bool              `json:"enableAsc,omitempty"`
	WGASC              *ndms.WireGuardASC `json:"wgAsc,omitempty"`
	RegenerateASC      bool               `json:"regenerateAsc,omitempty"`
	StageTransport     bool               `json:"stageTransport,omitempty"`
}

func (m *Manager) UpdateHub(ctx context.Context, req UpdateHubRequest) error {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return ErrNotConfigured
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		cfg.Hub.Name = strings.TrimSpace(*req.Name)
	}
	if req.ExternalHost != nil && strings.TrimSpace(*req.ExternalHost) != "" {
		cfg.Hub.ExternalHost = strings.TrimSpace(*req.ExternalHost)
	}
	if req.HasLocalSubnets || req.LocalSubnets != nil {
		cfg.Hub.LocalSubnets = normalizeCIDRList(req.LocalSubnets)
	}
	if req.AutoApproveSubnets != nil {
		cfg.Hub.AutoApproveSubnets = *req.AutoApproveSubnets
	}
	if req.AllowSpokeToSpoke != nil {
		cfg.Hub.AllowSpokeToSpoke = *req.AllowSpokeToSpoke
	}
	if cfg.Hub.WG != nil {
		targetPort := cfg.Hub.WG.ListenPort
		if req.WGListenPort != nil && *req.WGListenPort > 0 {
			targetPort = *req.WGListenPort
		}
		currentASCEnabled := cfg.Hub.WG.IsASCEnabled()
		targetASCEnabled := currentASCEnabled
		if req.EnableASC != nil {
			targetASCEnabled = *req.EnableASC
		}
		customASCProvided := req.WGASC != nil && req.WGASC.IsSet()
		transportChanged := targetPort != cfg.Hub.WG.ListenPort ||
			targetASCEnabled != currentASCEnabled ||
			req.RegenerateASC ||
			customASCProvided

		if transportChanged {
			var targetASC *ndms.WireGuardASC
			if targetASCEnabled {
				switch {
				case customASCProvided:
					targetASC = req.WGASC
				case req.RegenerateASC || !cfg.Hub.WG.ASC.IsSet():
					targetASC = generateDefaultASC()
				default:
					// Переиспользуем ранее сохранённые параметры ASC, чтобы повторное включение AWG
					// не меняло ссылку и не ломало уже подключённые AWG-узлы.
					targetASC = cfg.Hub.WG.ASC
				}
			}

			if req.StageTransport && len(cfg.Hub.Nodes) > 0 {
				cfg.Hub.WG.Pending = &PendingTransport{
					Version:    randomHex(6),
					ListenPort: targetPort,
					ASCEnabled: targetASCEnabled,
					ASC:        targetASC,
					CreatedAt:  time.Now(),
				}
				for i := range cfg.Hub.Nodes {
					cfg.Hub.Nodes[i].SyncedTransportVer = ""
				}
				m.logf("Подготовлен переход транспорта Хаба (ver=%s, port=%d, asc=%v): ожидаем синхронизацию узлов",
					cfg.Hub.WG.Pending.Version, targetPort, targetASCEnabled)
			} else {
				cfg.Hub.WG.ListenPort = targetPort
				en := targetASCEnabled
				cfg.Hub.WG.ASCEnabled = &en
				if targetASCEnabled && targetASC.IsSet() {
					cfg.Hub.WG.ASC = targetASC
				}
				// При выключении ASC намеренно НЕ затираем cfg.Hub.WG.ASC, чтобы его можно было вернуть без смены ссылки.
				cfg.Hub.WG.Pending = nil
				for i := range cfg.Hub.Nodes {
					cfg.Hub.Nodes[i].SyncedTransportVer = ""
				}
			}
		}
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return err
	}
	m.publish("hub.updated", map[string]any{"role": RoleHub})
	return nil
}

// ApplyPendingTransport завершает двухфазную миграцию транспорта на стороне Хаба.
func (m *Manager) ApplyPendingTransport(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil || cfg.Hub.WG == nil {
		return ErrNotConfigured
	}
	p := cfg.Hub.WG.Pending
	if p == nil {
		return errors.New("нет подготовленного перехода транспорта")
	}
	cfg.Hub.WG.ListenPort = p.ListenPort
	en := p.ASCEnabled
	cfg.Hub.WG.ASCEnabled = &en
	if p.ASCEnabled && p.ASC.IsSet() {
		cfg.Hub.WG.ASC = p.ASC
	}
	cfg.Hub.WG.Pending = nil
	for i := range cfg.Hub.Nodes {
		cfg.Hub.Nodes[i].SyncedTransportVer = ""
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return err
	}
	m.logf("Переход транспорта Хаба применён (port=%d, asc=%v)", cfg.Hub.WG.ListenPort, cfg.Hub.WG.IsASCEnabled())
	m.publish("hub.updated", map[string]any{"role": RoleHub})
	return nil
}

// CancelPendingTransport отменяет подготовленный переход транспорта.
func (m *Manager) CancelPendingTransport(_ context.Context) error {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil || cfg.Hub.WG == nil {
		return ErrNotConfigured
	}
	if cfg.Hub.WG.Pending == nil {
		return nil
	}
	cfg.Hub.WG.Pending = nil
	for i := range cfg.Hub.Nodes {
		cfg.Hub.Nodes[i].SyncedTransportVer = ""
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	m.logf("Подготовленный переход транспорта Хаба отменён")
	m.publish("hub.updated", map[string]any{"role": RoleHub})
	return nil
}

func (m *Manager) DeleteHub(ctx context.Context) error {
	m.PurgeAll(ctx)
	m.publish("hub.updated", map[string]any{"role": RoleNone})
	return nil
}

// --- Управление узлами Хаба ---

type AddNodeRequest struct {
	Name              string `json:"name"`
	Transport         string `json:"transport,omitempty"`
	Profile           string `json:"profile,omitempty"`
	AllowSpokeToSpoke bool   `json:"allowSpokeToSpoke"`
}

func (m *Manager) AddNode(ctx context.Context, req AddNodeRequest) (HubNode, string, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return HubNode{}, "", ErrNotConfigured
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return HubNode{}, "", errors.New("укажите имя узла")
	}
	if cfg.Hub.WG == nil || !cfg.Hub.WG.Enabled {
		return HubNode{}, "", errors.New("интерфейс WireGuard Хаба не инициализирован")
	}
	tunIP, err := allocateNextNodeIP(cfg.Hub.HubSubnet, cfg.Hub.Nodes)
	if err != nil {
		return HubNode{}, "", err
	}

	priv, pub, err := GenerateWGKeyPair()
	if err != nil {
		return HubNode{}, "", err
	}

	node := HubNode{
		ID:                "n-" + randomHex(4),
		Name:              name,
		Enabled:           true,
		Transport:         TransportNDMSWG,
		TunnelIP:          tunIP,
		Profile:           normalizeProfile(req.Profile),
		AllowSpokeToSpoke: req.AllowSpokeToSpoke,
		Token:             randomToken(24),
		WGPrivateKey:      priv,
		WGPublicKey:       pub,
	}

	cfg.Hub.Nodes = append(cfg.Hub.Nodes, node)
	if err := m.store.Save(cfg); err != nil {
		return HubNode{}, "", err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		log.Printf("[hub] applyHubRuntime after AddNode: %v", err)
	}
	invite, err := m.buildInvite(cfg.Hub, node)
	if err != nil {
		return node, "", err
	}
	m.publish("hub.node.changed", map[string]any{"nodeId": node.ID})
	return node, invite, nil
}

type UpdateNodeRequest struct {
	Name              *string  `json:"name,omitempty"`
	Enabled           *bool    `json:"enabled,omitempty"`
	Profile           *string  `json:"profile,omitempty"`
	AllowSpokeToSpoke *bool    `json:"allowSpokeToSpoke,omitempty"`
	ApprovedSubnets   []string `json:"approvedSubnets,omitempty"`
	HasApproved       bool     `json:"hasApproved,omitempty"`
	VirtualSubnet     *string  `json:"virtualSubnet,omitempty"`
}

func (m *Manager) UpdateNode(ctx context.Context, nodeID string, req UpdateNodeRequest) (HubNode, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return HubNode{}, ErrNotConfigured
	}
	idx := findNodeIdx(cfg.Hub.Nodes, nodeID)
	if idx < 0 {
		return HubNode{}, ErrNodeNotFound
	}
	n := &cfg.Hub.Nodes[idx]
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		n.Name = strings.TrimSpace(*req.Name)
	}
	if req.Enabled != nil {
		n.Enabled = *req.Enabled
	}
	if req.Profile != nil {
		n.Profile = normalizeProfile(*req.Profile)
	}
	if req.AllowSpokeToSpoke != nil {
		n.AllowSpokeToSpoke = *req.AllowSpokeToSpoke
	}
	if req.HasApproved || req.ApprovedSubnets != nil {
		n.ApprovedSubnets = filterSafeSubnets(req.ApprovedSubnets, cfg.Hub.LocalSubnets)
	}
	if req.VirtualSubnet != nil {
		vs := strings.TrimSpace(*req.VirtualSubnet)
		if vs == "" {
			n.VirtualSubnet = ""
		} else if canon, _, _, err := ndms.NormalizeNetworkCIDR(vs); err == nil {
			n.VirtualSubnet = canon
		}
	}
	saved := *n
	if err := m.store.Save(cfg); err != nil {
		return HubNode{}, err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return saved, err
	}
	m.publish("hub.node.changed", map[string]any{"nodeId": nodeID})
	return saved, nil
}

func (m *Manager) ApproveNodeSubnets(ctx context.Context, nodeID string, approve bool) (HubNode, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return HubNode{}, ErrNotConfigured
	}
	idx := findNodeIdx(cfg.Hub.Nodes, nodeID)
	if idx < 0 {
		return HubNode{}, ErrNodeNotFound
	}
	n := &cfg.Hub.Nodes[idx]
	if approve {
		combined := append(append([]string(nil), n.ApprovedSubnets...), n.PendingSubnets...)
		n.ApprovedSubnets = filterSafeSubnets(combined, cfg.Hub.LocalSubnets)
	}
	n.PendingSubnets = nil
	saved := *n
	if err := m.store.Save(cfg); err != nil {
		return HubNode{}, err
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return saved, err
	}
	m.publish("hub.node.changed", map[string]any{"nodeId": nodeID})
	return saved, nil
}

func (m *Manager) DeleteNode(ctx context.Context, nodeID string) error {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return ErrNotConfigured
	}
	idx := findNodeIdx(cfg.Hub.Nodes, nodeID)
	if idx < 0 {
		return ErrNodeNotFound
	}
	removedPubKey := cfg.Hub.Nodes[idx].WGPublicKey
	cfg.Hub.Nodes = append(cfg.Hub.Nodes[:idx], cfg.Hub.Nodes[idx+1:]...)
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if cfg.Hub.WG != nil && cfg.Hub.WG.NDMSIface != "" && removedPubKey != "" && m.pctx.OpkgTun != nil {
		_ = m.pctx.OpkgTun.SyncWireGuardPeers(ctx, cfg.Hub.WG.NDMSIface, buildWGHubPeers(cfg.Hub), []string{removedPubKey})
	}
	if err := m.applyHubRuntime(ctx); err != nil {
		return err
	}
	m.publish("hub.node.changed", map[string]any{"nodeId": nodeID, "removed": true})
	return nil
}

func (m *Manager) NodeInvite(nodeID string) (string, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return "", ErrNotConfigured
	}
	idx := findNodeIdx(cfg.Hub.Nodes, nodeID)
	if idx < 0 {
		return "", ErrNodeNotFound
	}
	return m.buildInvite(cfg.Hub, cfg.Hub.Nodes[idx])
}

func (m *Manager) buildInvite(hubCfg *HubConfig, node HubNode) (string, error) {
	hubTunIP, _, err := ndms.CIDRToIPMask(hubCfg.HubSubnet)
	if err != nil {
		return "", err
	}
	_, _, pin, err := EnsureHubTLS(m.stateDir, hubTunIP)
	if err != nil {
		return "", err
	}
	var hubLanIP string
	if m.pctx.OpkgTun != nil {
		hubLanIP = m.pctx.OpkgTun.GetHomeBridgeIP(context.Background())
	}
	p := InvitePayload{
		HubName:    hubCfg.Name,
		NodeName:   node.Name,
		Host:       hubCfg.ExternalHost,
		HubLanIP:   hubLanIP,
		Transport:  TransportNDMSWG,
		HubTunIP:   hubTunIP,
		NodeTunIP:  node.TunnelIP + "/32",
		CtrlPort:   hubCfg.ControlPort,
		CtrlPin:    pin,
		NodeToken:  node.Token,
		HubSubnets: hubCfg.LocalSubnets,
		Profile:    node.Profile,
	}
	if hubCfg.WG != nil {
		p.Port = hubCfg.WG.ListenPort
		p.WGPrivateKey = node.WGPrivateKey
		p.WGHubPubKey = hubCfg.WG.PublicKey
		p.ASC = hubCfg.WG.EffectiveASC()
	}
	return EncodeInvite(p)
}

// --- Подключение узла (Spoke) ---

type DecodedInviteCheck struct {
	Invite                 *InvitePayload           `json:"invite"`
	LocalSubnets           []ndms.IfaceSubnet       `json:"localSubnets"`
	ConflictingCIDRs       []string                 `json:"conflictingCidrs,omitempty"`
	HasWireGuard           bool                     `json:"hasWireGuard"`
	SuggestedSubnets       []string                 `json:"suggestedSubnets,omitempty"`
	SuggestedVirtualSubnet string                   `json:"suggestedVirtualSubnet,omitempty"`
	AvailableExits         []exitreg.ExitDescriptor `json:"availableExits,omitempty"`
}

func (m *Manager) DecodeInviteWithCheck(ctx context.Context, raw string) (*DecodedInviteCheck, error) {
	inv, err := DecodeInvite(raw)
	if err != nil {
		return nil, err
	}
	res := &DecodedInviteCheck{
		Invite:       inv,
		HasWireGuard: true,
	}
	if m.pctx.Exits != nil {
		res.AvailableExits = m.pctx.Exits.List()
	}
	var allUsed []string
	allUsed = append(allUsed, inv.HubSubnets...)
	if m.pctx.OpkgTun != nil {
		res.HasWireGuard = m.pctx.OpkgTun.HasWireGuardComponent(ctx)
		if subs, err := m.pctx.OpkgTun.ListInterfaceSubnets(ctx); err == nil {
			for _, s := range subs {
				allUsed = append(allUsed, s.CIDR)
				if isLANInterface(s.Name) {
					res.LocalSubnets = append(res.LocalSubnets, s)
					conflict := false
					for _, hs := range inv.HubSubnets {
						if ndms.CIDRsOverlap(s.CIDR, hs) {
							conflict = true
							res.ConflictingCIDRs = append(res.ConflictingCIDRs, s.CIDR)
							break
						}
					}
					if !conflict && s.Name == "Bridge0" {
						res.SuggestedSubnets = append(res.SuggestedSubnets, s.CIDR)
					}
				}
			}
		}
	}
	if len(res.ConflictingCIDRs) > 0 {
		res.SuggestedVirtualSubnet = DeriveNodeVirtualSubnet(inv.NodeTunIP, allUsed)
	}
	return res, nil
}

type ConnectSpokeRequest struct {
	Invite           string   `json:"invite"`
	LocalSubnets     []string `json:"localSubnets,omitempty"`
	AllowRemoteAdmin *bool    `json:"allowRemoteAdmin,omitempty"`
	VirtualSubnet    string   `json:"virtualSubnet,omitempty"`
	ViaExitIface     string   `json:"viaExitIface,omitempty"`     // опционально: имя OpkgTunN из VK TURN
	ViaExitName      string   `json:"viaExitName,omitempty"`      // опционально: имя выбранного туннеля
	EndpointOverride string   `json:"endpointOverride,omitempty"` // опционально: внутренний IP Хаба (10.77.66.1 или 192.168.10.1)
}

func (m *Manager) ConnectSpoke(ctx context.Context, req ConnectSpokeRequest) error {
	inv, err := DecodeInvite(req.Invite)
	if err != nil {
		return err
	}
	if m.pctx.OpkgTun != nil && !m.pctx.OpkgTun.HasWireGuardComponent(ctx) {
		return errors.New("в прошивке KeeneticOS не установлен системный компонент «WireGuard VPN» — установите его в веб-интерфейсе Keenetic")
	}

	allowAdmin := true
	if req.AllowRemoteAdmin != nil {
		allowAdmin = *req.AllowRemoteAdmin
	}

	viaIface := strings.TrimSpace(req.ViaExitIface)
	viaName := strings.TrimSpace(req.ViaExitName)
	epOverride := strings.TrimSpace(req.EndpointOverride)
	if viaIface != "" && epOverride == "" {
		if inv.HubLanIP != "" {
			epOverride = inv.HubLanIP
		} else {
			return errors.New("укажите внутренний IP Хаба внутри туннеля (например, 10.77.66.1 или 192.168.10.1)")
		}
	}

	m.PurgeAll(ctx)

	var ndmsIface, kernelIface string
	if m.pctx.OpkgTun != nil {
		iface, err := m.pctx.OpkgTun.AllocateFreeWireGuard(ctx, nil)
		if err != nil {
			return err
		}
		ndmsIface = iface
		kernelIface = m.pctx.OpkgTun.ResolveKernelName(ctx, iface)
	}

	vs := strings.TrimSpace(req.VirtualSubnet)
	if vs != "" {
		if canon, _, _, err := ndms.NormalizeNetworkCIDR(vs); err == nil {
			vs = canon
		}
	}

	cfg := Config{
		Role: RoleSpoke,
		Spoke: &SpokeConfig{
			HubName:          inv.HubName,
			HubHost:          inv.Host,
			HubLanIP:         inv.HubLanIP,
			ViaExitIface:     viaIface,
			ViaExitName:      viaName,
			EndpointOverride: epOverride,
			Transport:        TransportNDMSWG,
			Port:             inv.Port,
			HubTunIP:         inv.HubTunIP,
			NodeTunIP:        inv.NodeTunIP,
			CtrlPort:         inv.CtrlPort,
			CtrlPin:          inv.CtrlPin,
			NodeToken:        inv.NodeToken,
			Profile:          inv.Profile,
			AllowRemoteAdmin: allowAdmin,
			LocalSubnets:     normalizeCIDRList(req.LocalSubnets),
			HubSubnets:       normalizeCIDRList(inv.HubSubnets),
			VirtualSubnet:    vs,
			NDMSIface:        ndmsIface,
			KernelIface:      kernelIface,
			WGPrivateKey:     inv.WGPrivateKey,
			WGHubPubKey:      inv.WGHubPubKey,
			ASC:              inv.ASC,
		},
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applySpokeRuntime(ctx); err != nil {
		return err
	}
	m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	return nil
}

type UpdateSpokeRequest struct {
	Invite           string   `json:"invite,omitempty"`
	LocalSubnets     []string `json:"localSubnets,omitempty"`
	HasLocalSubnets  bool     `json:"hasLocalSubnets,omitempty"`
	AllowRemoteAdmin *bool    `json:"allowRemoteAdmin,omitempty"`
	VirtualSubnet    *string  `json:"virtualSubnet,omitempty"`
	ViaExitIface     *string  `json:"viaExitIface,omitempty"`
	ViaExitName      *string  `json:"viaExitName,omitempty"`
	EndpointOverride *string  `json:"endpointOverride,omitempty"`
}

func (m *Manager) UpdateSpoke(ctx context.Context, req UpdateSpokeRequest) error {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil {
		return ErrNotConfigured
	}
	sp := cfg.Spoke
	inviteUpdated := false
	if rawInv := strings.TrimSpace(req.Invite); rawInv != "" {
		inv, err := DecodeInvite(rawInv)
		if err != nil {
			return err
		}
		sp.HubName = inv.HubName
		sp.HubHost = inv.Host
		sp.HubLanIP = inv.HubLanIP
		sp.Port = inv.Port
		sp.HubTunIP = inv.HubTunIP
		sp.NodeTunIP = inv.NodeTunIP
		sp.CtrlPort = inv.CtrlPort
		sp.CtrlPin = inv.CtrlPin
		sp.NodeToken = inv.NodeToken
		sp.Profile = inv.Profile
		if len(inv.HubSubnets) > 0 {
			sp.HubSubnets = normalizeCIDRList(inv.HubSubnets)
		}
		sp.WGPrivateKey = inv.WGPrivateKey
		sp.WGHubPubKey = inv.WGHubPubKey
		sp.ASC = inv.ASC
		sp.PendingTransport = nil
		sp.PrevPort = 0
		sp.PrevASC = nil
		inviteUpdated = true
		m.logf("Параметры подключения узла обновлены по ссылке klhub:// (%s:%d, asc=%v)", sp.HubHost, sp.Port, sp.ASC.IsSet())
	}
	if req.HasLocalSubnets || req.LocalSubnets != nil {
		sp.LocalSubnets = normalizeCIDRList(req.LocalSubnets)
	}
	if req.AllowRemoteAdmin != nil {
		sp.AllowRemoteAdmin = *req.AllowRemoteAdmin
	}
	if req.VirtualSubnet != nil {
		vs := strings.TrimSpace(*req.VirtualSubnet)
		if vs == "" {
			sp.VirtualSubnet = ""
		} else if canon, _, _, err := ndms.NormalizeNetworkCIDR(vs); err == nil {
			sp.VirtualSubnet = canon
		}
	}
	if req.ViaExitIface != nil {
		viaIface := strings.TrimSpace(*req.ViaExitIface)
		if viaIface != sp.ViaExitIface && sp.ViaEndpointRoute != "" && sp.ViaExitIface != "" && m.pctx.OpkgTun != nil {
			_ = m.pctx.OpkgTun.RemoveRoute(ctx, sp.ViaEndpointRoute, sp.ViaExitIface)
			sp.ViaEndpointRoute = ""
		}
		sp.ViaExitIface = viaIface
		if viaIface == "" {
			sp.ViaExitName = ""
			sp.EndpointOverride = ""
		} else {
			if req.ViaExitName != nil {
				sp.ViaExitName = strings.TrimSpace(*req.ViaExitName)
			}
			if req.EndpointOverride != nil {
				sp.EndpointOverride = strings.TrimSpace(*req.EndpointOverride)
			}
			if sp.EndpointOverride == "" && sp.HubLanIP != "" {
				sp.EndpointOverride = sp.HubLanIP
			}
		}
	} else if req.EndpointOverride != nil && sp.ViaExitIface != "" {
		sp.EndpointOverride = strings.TrimSpace(*req.EndpointOverride)
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applySpokeRuntime(ctx); err != nil {
		return err
	}
	if inviteUpdated {
		go func() {
			tctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = m.TriggerSpokeCheckin(tctx)
		}()
	}
	m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	return nil
}

// ToggleSpoke включает или приостанавливает подключение Узла без удаления конфигурации и ссылки.
func (m *Manager) ToggleSpoke(ctx context.Context, enabled bool) error {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil {
		return ErrNotConfigured
	}
	sp := cfg.Spoke
	if !enabled && sp.IsEnabled() {
		m.sendSpokeGoodbyeBestEffort(ctx, sp)
	}
	v := enabled
	sp.Enabled = &v
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := m.applySpokeRuntime(ctx); err != nil {
		return err
	}
	m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	return nil
}

func (m *Manager) sendSpokeGoodbyeBestEffort(ctx context.Context, sp *SpokeConfig) {
	if sp == nil || sp.HubTunIP == "" || sp.NodeToken == "" {
		return
	}
	gbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := SendGoodbye(gbCtx, sp.HubTunIP, sp.CtrlPort, sp.CtrlPin, sp.NodeToken); err != nil {
		m.logf("goodbye -> %s:%d (best-effort): %v", sp.HubTunIP, sp.CtrlPort, err)
	} else {
		m.logf("goodbye -> %s:%d отправлен", sp.HubTunIP, sp.CtrlPort)
	}
}

func (m *Manager) DisconnectSpoke(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role == RoleSpoke && cfg.Spoke != nil && cfg.Spoke.IsEnabled() {
		m.sendSpokeGoodbyeBestEffort(ctx, cfg.Spoke)
	}
	m.PurgeAll(ctx)
	m.publish("hub.updated", map[string]any{"role": RoleNone})
	return nil
}

// --- Применение рантайма Хаба и Узла ---

func (m *Manager) applyHubRuntime(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return nil
	}
	hubCfg := cfg.Hub
	hubTunIP, hubMask, err := ndms.CIDRToIPMask(hubCfg.HubSubnet)
	if err != nil {
		return err
	}
	certPath, keyPath, _, err := EnsureHubTLS(m.stateDir, hubTunIP)
	if err != nil {
		return err
	}

	// Запускаем Control API (если ещё не запущен).
	m.mu.Lock()
	if m.ctrlSrv == nil {
		srv, err := startControlServer(hubCfg.ControlPort, certPath, keyPath, m.handleCheckin, m.handleGoodbye)
		if err != nil {
			m.mu.Unlock()
			return err
		}
		m.ctrlSrv = srv
	}
	m.mu.Unlock()

	if hubCfg.AppliedRoutes == nil {
		hubCfg.AppliedRoutes = map[string][]string{}
	}

	var fwRules []netctrl.HubFirewallRule
	if hubCfg.WG != nil && hubCfg.WG.Enabled {
		peers := buildWGHubPeers(hubCfg)
		if m.pctx.OpkgTun != nil && hubCfg.WG.NDMSIface != "" {
			if err := m.pctx.OpkgTun.EnsureWireGuardUp(ctx, ndms.WireGuardSpec{
				Name:        hubCfg.WG.NDMSIface,
				Description: "kl-hub // " + hubCfg.Name,
				PrivateKey:  hubCfg.WG.PrivateKey,
				ListenPort:  hubCfg.WG.ListenPort,
				IP:          hubTunIP,
				Mask:        hubMask,
				MTU:         1360,
				ASC:         hubCfg.WG.EffectiveASC(),
				Peers:       peers,
			}); err != nil {
				m.logf("EnsureWireGuardUp(%s) error: %v", hubCfg.WG.NDMSIface, err)
			} else {
				m.logf("Хаб %s (%s :%d, asc=%v, peers=%d) применён", hubCfg.Name, hubCfg.WG.NDMSIface, hubCfg.WG.ListenPort, hubCfg.WG.IsASCEnabled(), len(peers))
			}
			hubCfg.WG.KernelIface = m.pctx.OpkgTun.ResolveKernelName(ctx, hubCfg.WG.NDMSIface)

			desiredRoutes := collectHubRoutesForTransport(hubCfg, TransportNDMSWG)
			prevRoutes := hubCfg.AppliedRoutes[hubCfg.WG.NDMSIface]
			if err := m.pctx.OpkgTun.SyncRoutes(ctx, hubCfg.WG.NDMSIface, desiredRoutes, prevRoutes); err != nil {
				m.logf("SyncRoutes(%s) error: %v", hubCfg.WG.NDMSIface, err)
			} else if len(desiredRoutes) > 0 {
				m.logf("Маршруты Хаба (%s): %s", hubCfg.WG.NDMSIface, strings.Join(desiredRoutes, ", "))
			}
			hubCfg.AppliedRoutes[hubCfg.WG.NDMSIface] = desiredRoutes
		}

		fwRule := buildHubFirewallRule(hubCfg, "wg", hubCfg.WG.KernelIface, hubCfg.WG.ListenPort, nil, 0, TransportNDMSWG)
		// Симметричный 1:1 NETMAP для основного LAN-сегмента Хаба (например 10.100.1.0/24 -> 192.168.1.0/24),
		// чтобы узлы с совпадающей локальной подсетью могли обращаться к устройствам Хаба.
		if hubReal := m.resolvePrimaryHubLAN(ctx, hubCfg); hubReal != "" {
			fwRule.NetmapRealCIDR = hubReal
			fwRule.NetmapVirtualCIDR = DeriveHubVirtualSubnet(hubCfg.HubSubnet)
		}
		// Открываем веб-панели Хаба (KeenLoom + Keenetic) со стороны туннеля для узлов с объединением подсетей.
		if m.pctx.Settings != nil {
			if lp := m.pctx.Settings.Get().ListenPort; lp > 0 {
				fwRule.AdminPorts = append(fwRule.AdminPorts, lp)
			}
		}
		if m.pctx.OpkgTun != nil {
			if hp, ok := m.pctx.OpkgTun.GetHTTPPort(ctx); ok && hp > 0 {
				fwRule.AdminPorts = append(fwRule.AdminPorts, hp)
			}
		}
		fwRules = append(fwRules, fwRule)
	}

	_ = m.store.Save(cfg)

	if m.pctx.Firewall != nil {
		if err := m.pctx.Firewall.SetHubRules(ModuleID, fwRules); err != nil {
			m.logf("SetHubRules error: %v", err)
		}
	}
	return nil
}

func (m *Manager) applySpokeRuntime(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil {
		return nil
	}
	sp := cfg.Spoke

	// Если узел поставлен на паузу (тумблер выключен) — останавливаем check-in, гасим WG и очищаем маршруты/фаервол, сохраняя конфиг.
	if !sp.IsEnabled() {
		m.mu.Lock()
		if m.spokeCancel != nil {
			m.spokeCancel()
			m.spokeCancel = nil
		}
		m.lastSpokeCheckin = time.Time{}
		m.lastSpokeErr = ""
		m.mu.Unlock()
		if m.pctx.OpkgTun != nil {
			if sp.NDMSIface != "" {
				for _, r := range sp.AppliedRoutes {
					_ = m.pctx.OpkgTun.RemoveRoute(ctx, r, sp.NDMSIface)
				}
				_ = m.pctx.OpkgTun.SafeDeleteWireGuard(ctx, sp.NDMSIface)
			}
			if sp.ViaEndpointRoute != "" && sp.ViaExitIface != "" {
				_ = m.pctx.OpkgTun.RemoveRoute(ctx, sp.ViaEndpointRoute, sp.ViaExitIface)
				sp.ViaEndpointRoute = ""
			}
		}
		sp.AppliedRoutes = nil
		_ = m.store.Save(cfg)
		if m.pctx.Firewall != nil {
			_ = m.pctx.Firewall.SetHubRules(ModuleID, nil)
		}
		m.logf("Узел %s приостановлен (тумблер выключен)", sp.HubName)
		return nil
	}

	nodeIP, _, err := ndms.CIDRToIPMask(sp.NodeTunIP)
	if err != nil {
		nodeIP = strings.Split(sp.NodeTunIP, "/")[0]
	}

	// Собираем реальные локальные LAN-подсети роутера, чтобы точно определять конфликт с Хабом.
	var routerLANSubnets []string
	if m.pctx.OpkgTun != nil {
		if subs, err := m.pctx.OpkgTun.ListInterfaceSubnets(ctx); err == nil {
			for _, s := range subs {
				if isLANInterface(s.Name) {
					routerLANSubnets = append(routerLANSubnets, s.CIDR)
				}
			}
		}
	}
	conflictCheckSet := append(append([]string(nil), sp.LocalSubnets...), routerLANSubnets...)

	desiredRoutes := []string{sp.HubTunIP + "/32"}
	if sp.Profile == ProfileBidirectional {
		hubConflict := false
		for _, s := range sp.HubSubnets {
			if overlapsAny(s, conflictCheckSet) {
				hubConflict = true
			} else {
				desiredRoutes = append(desiredRoutes, s)
			}
		}
		// Если локальная подсеть Хаба (например 192.168.1.0/24) совпадает с нашей — маршрутизируем виртуальную 1:1 подсеть Хаба (10.100.1.0/24).
		if hubConflict && sp.HubVirtualSubnet != "" && !overlapsAny(sp.HubVirtualSubnet, conflictCheckSet) {
			desiredRoutes = append(desiredRoutes, sp.HubVirtualSubnet)
		}
		if sp.AllowSpokeToSpoke {
			for _, s := range sp.RemoteNodeSubnets {
				if !overlapsAny(s, conflictCheckSet) {
					desiredRoutes = append(desiredRoutes, s)
				}
			}
			for _, rp := range sp.RemotePeers {
				if rp.TunnelIP != "" {
					desiredRoutes = append(desiredRoutes, rp.TunnelIP+"/32")
				}
			}
		}
	}
	desiredRoutes = normalizeCIDRList(desiredRoutes)

	if m.pctx.OpkgTun != nil && sp.NDMSIface != "" {
		endpointHost := sp.HubHost
		mtu := 1360
		if sp.ViaExitIface != "" && sp.EndpointOverride != "" {
			endpointHost = sp.EndpointOverride
			mtu = 1200 // безопасный MTU поверх VK TURN (1280/1300) без фрагментации
			if parsed := net.ParseIP(sp.EndpointOverride).To4(); parsed != nil {
				hostCIDR := parsed.String() + "/32"
				if sp.ViaEndpointRoute != "" && sp.ViaEndpointRoute != hostCIDR {
					_ = m.pctx.OpkgTun.RemoveRoute(ctx, sp.ViaEndpointRoute, sp.ViaExitIface)
				}
				if err := m.pctx.OpkgTun.EnsureRoute(ctx, hostCIDR, sp.ViaExitIface); err != nil {
					log.Printf("[hub] EnsureRoute via %s (%s): %v", sp.ViaExitIface, hostCIDR, err)
				} else {
					sp.ViaEndpointRoute = hostCIDR
				}
			}
		}
		allowed := append([]string(nil), desiredRoutes...)
		if err := m.pctx.OpkgTun.EnsureWireGuardUp(ctx, ndms.WireGuardSpec{
			Name:        sp.NDMSIface,
			Description: "kl-hub // " + sp.HubName,
			PrivateKey:  sp.WGPrivateKey,
			IP:          nodeIP,
			Mask:        "255.255.255.255",
			MTU:         mtu,
			ASC:         sp.ASC,
			Peers: []ndms.WireGuardPeerSpec{
				{
					PublicKey:   sp.WGHubPubKey,
					Description: sp.HubName,
					Endpoint:    fmt.Sprintf("%s:%d", endpointHost, sp.Port),
					AllowedIPs:  allowed,
					Keepalive:   25,
				},
			},
		}); err != nil {
			m.logf("EnsureWireGuardUp spoke (%s) error: %v", sp.NDMSIface, err)
		} else {
			m.logf("Узел %s (%s -> %s:%d, ip=%s, asc=%v) применён", sp.HubName, sp.NDMSIface, endpointHost, sp.Port, nodeIP, sp.ASC.IsSet())
		}
		sp.KernelIface = m.pctx.OpkgTun.ResolveKernelName(ctx, sp.NDMSIface)
		if err := m.pctx.OpkgTun.SyncRoutes(ctx, sp.NDMSIface, desiredRoutes, sp.AppliedRoutes); err != nil {
			m.logf("SyncRoutes spoke (%s) error: %v", sp.NDMSIface, err)
		}
		sp.AppliedRoutes = desiredRoutes
		_ = m.store.Save(cfg)
	}

	var adminPorts []int
	if sp.AllowRemoteAdmin {
		if m.pctx.Settings != nil {
			if lp := m.pctx.Settings.Get().ListenPort; lp > 0 {
				adminPorts = append(adminPorts, lp)
			}
		}
		if m.pctx.OpkgTun != nil {
			if hp, ok := m.pctx.OpkgTun.GetHTTPPort(ctx); ok && hp > 0 {
				adminPorts = append(adminPorts, hp)
			}
		}
		// Явно разрешаем SSH Keenetic (22) и SSH Entware (222) со стороны туннеля Хаба.
		adminPorts = append(adminPorts, 22, 222)
	}

	var remoteSubs []string
	remoteSubs = append(remoteSubs, sp.HubSubnets...)
	if sp.HubVirtualSubnet != "" {
		remoteSubs = append(remoteSubs, sp.HubVirtualSubnet)
	}
	if sp.AllowSpokeToSpoke {
		remoteSubs = append(remoteSubs, sp.RemoteNodeSubnets...)
	}

	var netmapReal, netmapVirt string
	if sp.VirtualSubnet != "" {
		netmapVirt = sp.VirtualSubnet
		// Для 1:1 NETMAP берём именно конфликтующий с Хабом LAN-сегмент (обычно Bridge0 192.168.1.0/24).
		if m.pctx.OpkgTun != nil {
			if subs, err := m.pctx.OpkgTun.ListInterfaceSubnets(ctx); err == nil {
				for _, s := range subs {
					if isLANInterface(s.Name) && overlapsAny(s.CIDR, sp.HubSubnets) {
						netmapReal = s.CIDR
						break
					}
				}
				if netmapReal == "" {
					for _, s := range subs {
						if s.Name == "Bridge0" {
							netmapReal = s.CIDR
							break
						}
					}
				}
			}
		}
		if netmapReal == "" && len(sp.LocalSubnets) > 0 {
			netmapReal = sp.LocalSubnets[0]
		}
	}
	fwdLocal := append([]string(nil), sp.LocalSubnets...)
	if netmapReal != "" && !toSet(fwdLocal)[netmapReal] {
		fwdLocal = append(fwdLocal, netmapReal)
	}

	fwRule := netctrl.HubFirewallRule{
		ID:                "spoke",
		KernelIface:       sp.KernelIface,
		Role:              RoleSpoke,
		HubSubnet:         sp.HubTunIP + "/32",
		AdminPorts:        adminPorts,
		LocalSubnets:      fwdLocal,
		RemoteSubnets:     remoteSubs,
		AllowHubToSpoke:   sp.Profile == ProfileHubToSpoke || sp.Profile == ProfileBidirectional,
		AllowSpokeToHub:   sp.Profile == ProfileBidirectional,
		NetmapRealCIDR:    netmapReal,
		NetmapVirtualCIDR: netmapVirt,
	}
	if m.pctx.Firewall != nil {
		if err := m.pctx.Firewall.SetHubRules(ModuleID, []netctrl.HubFirewallRule{fwRule}); err != nil {
			m.logf("SetHubRules spoke error: %v", err)
		}
	}

	m.ensureSpokeCheckinLoop()
	return nil
}

func (m *Manager) ensureSpokeCheckinLoop() {
	m.mu.Lock()
	if m.spokeCancel != nil {
		m.mu.Unlock()
		return
	}
	loopCtx, cancel := context.WithCancel(context.Background())
	m.spokeCancel = cancel
	m.mu.Unlock()

	go func() {
		// Быстрые ретраи при первичном поднятии туннеля (3s -> 5s -> 8s -> 15s),
		// затем спокойный heartbeat раз в 60 секунд (или раз в 10s, если Хаб готовит миграцию транспорта).
		backoff := []time.Duration{3 * time.Second, 5 * time.Second, 8 * time.Second, 15 * time.Second}
		attempt := 0
		consecErrs := 0
		for {
			wait := 60 * time.Second
			if m.hasSpokePendingTransport() {
				wait = 10 * time.Second
			}
			if attempt < len(backoff) {
				wait = backoff[attempt]
			}
			select {
			case <-loopCtx.Done():
				return
			case <-time.After(wait):
			}
			if err := m.TriggerSpokeCheckin(loopCtx); err == nil {
				attempt = len(backoff) // связь установлена -> переходим на штатный heartbeat
				consecErrs = 0
			} else {
				consecErrs++
				if m.hasSpokePendingTransport() && consecErrs >= 2 {
					if !m.hasSpokePrevTransport() {
						if m.switchSpokeToPendingTransport(loopCtx) {
							consecErrs = 0
							attempt = 0 // сразу пробуем check-in на новом транспорте через 3s
							continue
						}
					} else {
						// Новый транспорт тоже не отвечает -> откатываемся на прежний, сохраняя PendingTransport.
						if m.rollbackSpokeTransport(loopCtx) {
							consecErrs = 0
							attempt = len(backoff)
							continue
						}
					}
				}
				if attempt < len(backoff)-1 {
					attempt++
				}
			}
		}
	}()
}

func (m *Manager) hasSpokePendingTransport() bool {
	cfg := m.store.Get()
	return cfg.Role == RoleSpoke && cfg.Spoke != nil && cfg.Spoke.IsEnabled() && cfg.Spoke.PendingTransport != nil
}

func (m *Manager) hasSpokePrevTransport() bool {
	cfg := m.store.Get()
	return cfg.Role == RoleSpoke && cfg.Spoke != nil && cfg.Spoke.PrevPort > 0
}

func (m *Manager) switchSpokeToPendingTransport(ctx context.Context) bool {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil || cfg.Spoke.PendingTransport == nil {
		return false
	}
	sp := cfg.Spoke
	p := sp.PendingTransport
	sp.PrevPort = sp.Port
	sp.PrevASC = sp.ASC
	sp.Port = p.ListenPort
	if p.ASCEnabled {
		sp.ASC = p.ASC
	} else {
		sp.ASC = nil
	}
	if err := m.store.Save(cfg); err != nil {
		return false
	}
	m.logf("Связь по прежнему транспорту потеряна — пробуем применить подготовленный переход (port=%d, asc=%v)", sp.Port, sp.ASC.IsSet())
	_ = m.applySpokeRuntime(ctx)
	m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	return true
}

func (m *Manager) rollbackSpokeTransport(ctx context.Context) bool {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil || cfg.Spoke.PrevPort <= 0 {
		return false
	}
	sp := cfg.Spoke
	sp.Port = sp.PrevPort
	sp.ASC = sp.PrevASC
	sp.PrevPort = 0
	sp.PrevASC = nil
	if err := m.store.Save(cfg); err != nil {
		return false
	}
	m.logf("Подготовленный транспорт пока недоступен — откат на прежние параметры (port=%d, asc=%v)", sp.Port, sp.ASC.IsSet())
	_ = m.applySpokeRuntime(ctx)
	m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	return true
}

// TriggerSpokeCheckin отправляет текущий статус и подсети узла на Хаб и применяет ответ.
func (m *Manager) TriggerSpokeCheckin(ctx context.Context) error {
	cfg := m.store.Get()
	if cfg.Role != RoleSpoke || cfg.Spoke == nil {
		return ErrNotConfigured
	}
	sp := cfg.Spoke
	if !sp.IsEnabled() {
		return nil
	}

	req := CheckinRequest{
		KeenloomVer:     version.Version,
		RemoteAdmin:     sp.AllowRemoteAdmin,
		ReportedSubnets: sp.LocalSubnets,
		VirtualSubnet:   sp.VirtualSubnet,
	}
	if sp.PendingTransport != nil {
		req.SyncedTransportVer = sp.PendingTransport.Version
	}
	if m.pctx.Settings != nil {
		req.KeenloomPort = m.pctx.Settings.Get().ListenPort
	}
	if hp := m.cachedNDMSHTTPPort(ctx); hp > 0 {
		req.NDMSHTTPPort = hp
	}
	if subs := m.cachedLAN(ctx); len(subs) > 0 {
		names := map[string]string{}
		for _, s := range subs {
			names[s.CIDR] = s.Name
			if sp.VirtualSubnet != "" && req.VirtualSourceBridge == "" && overlapsAny(s.CIDR, sp.HubSubnets) {
				req.VirtualSourceBridge = s.Name
			}
		}
		if sp.VirtualSubnet != "" && req.VirtualSourceBridge == "" {
			for _, s := range subs {
				if s.Name == "Bridge0" {
					req.VirtualSourceBridge = s.Name
					break
				}
			}
		}
		if len(names) > 0 {
			req.SubnetNames = names
		}
	}
	if info := m.cachedRouterInfo(ctx); info.Model != "" || info.Release != "" {
		req.Model = info.Model
		req.OSVersion = info.Release
	}

	resp, err := SendCheckin(ctx, sp.HubTunIP, sp.CtrlPort, sp.CtrlPin, sp.NodeToken, req)
	m.mu.Lock()
	if err != nil {
		prevErr := m.lastSpokeErr
		m.lastSpokeErr = err.Error()
		m.mu.Unlock()
		m.logf("check-in -> %s:%d error: %v", sp.HubTunIP, sp.CtrlPort, err)
		if prevErr != err.Error() {
			m.publish("hub.updated", map[string]any{"role": RoleSpoke})
		}
		return err
	}
	wasErr := m.lastSpokeErr != "" || m.lastSpokeCheckin.IsZero()
	m.lastSpokeCheckin = time.Now()
	m.lastSpokeErr = ""
	m.mu.Unlock()
	m.logf("check-in -> %s:%d OK (profile=%s, hubSubnets=%v)", sp.HubTunIP, sp.CtrlPort, resp.Profile, resp.HubSubnets)
	if wasErr {
		m.publish("hub.updated", map[string]any{"role": RoleSpoke})
	}

	routesChanged := false
	metaChanged := false
	if resp.Profile != "" && resp.Profile != sp.Profile {
		sp.Profile = resp.Profile
		routesChanged = true
	}
	if resp.AllowSpokeToSpoke != sp.AllowSpokeToSpoke {
		sp.AllowSpokeToSpoke = resp.AllowSpokeToSpoke
		routesChanged = true
	}
	if !equalStringSlices(sp.HubSubnets, resp.HubSubnets) {
		sp.HubSubnets = resp.HubSubnets
		routesChanged = true
	}
	if resp.HubVirtualSubnet != sp.HubVirtualSubnet {
		sp.HubVirtualSubnet = resp.HubVirtualSubnet
		routesChanged = true
	}
	if !equalStringSlices(sp.RemoteNodeSubnets, resp.RemoteNodeSubnets) {
		sp.RemoteNodeSubnets = resp.RemoteNodeSubnets
		routesChanged = true
	}
	if resp.HubName != "" && resp.HubName != sp.HubName {
		sp.HubName = resp.HubName
		metaChanged = true
	}
	if resp.HubModel != sp.HubModel || resp.HubOSVersion != sp.HubOSVersion ||
		resp.HubKeenloomPort != sp.HubKeenloomPort || resp.HubNDMSHTTPPort != sp.HubNDMSHTTPPort {
		sp.HubModel = resp.HubModel
		sp.HubOSVersion = resp.HubOSVersion
		sp.HubKeenloomPort = resp.HubKeenloomPort
		sp.HubNDMSHTTPPort = resp.HubNDMSHTTPPort
		metaChanged = true
	}
	if !equalStringMap(sp.HubSubnetNames, resp.HubSubnetNames) {
		sp.HubSubnetNames = resp.HubSubnetNames
		metaChanged = true
	}
	if !equalRemotePeers(sp.RemotePeers, resp.RemotePeers) {
		prevPeerCount := len(sp.RemotePeers)
		sp.RemotePeers = resp.RemotePeers
		metaChanged = true
		if len(resp.RemotePeers) != prevPeerCount {
			routesChanged = true
		}
	}
	needTransportAck := false
	if resp.PendingTransport != nil {
		if sp.PendingTransport == nil || sp.PendingTransport.Version != resp.PendingTransport.Version {
			sp.PendingTransport = resp.PendingTransport
			metaChanged = true
			needTransportAck = true
			m.logf("Получен подготовленный переход транспорта от Хаба (ver=%s, port=%d, asc=%v)",
				resp.PendingTransport.Version, resp.PendingTransport.ListenPort, resp.PendingTransport.ASCEnabled)
		}
	} else if sp.PendingTransport != nil || sp.PrevPort != 0 || sp.PrevASC != nil {
		sp.PendingTransport = nil
		sp.PrevPort = 0
		sp.PrevASC = nil
		metaChanged = true
		m.logf("Миграция транспорта с Хабом завершена (port=%d, asc=%v)", sp.Port, sp.ASC.IsSet())
	}
	if routesChanged || metaChanged {
		if err := m.store.Save(cfg); err == nil && routesChanged {
			_ = m.applySpokeRuntime(ctx)
		}
		if !wasErr {
			m.publish("hub.updated", map[string]any{"role": RoleSpoke})
		}
	}
	if needTransportAck && sp.PendingTransport != nil {
		// Сразу отправляем подтверждение готовности на Хаб, не дожидаясь следующего 60s heartbeat.
		req.SyncedTransportVer = sp.PendingTransport.Version
		_, _ = SendCheckin(ctx, sp.HubTunIP, sp.CtrlPort, sp.CtrlPin, sp.NodeToken, req)
	}
	return nil
}

// handleCheckin обрабатывает входящий check-in от узла на стороне Хаба.
func (m *Manager) handleCheckin(ctx context.Context, token string, req CheckinRequest) (*CheckinResponse, int, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return nil, http.StatusServiceUnavailable, ErrNotConfigured
	}
	idx := -1
	for i := range cfg.Hub.Nodes {
		if constantTimeEqual(cfg.Hub.Nodes[i].Token, token) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, http.StatusUnauthorized, errors.New("invalid node token")
	}
	n := &cfg.Hub.Nodes[idx]
	if !n.Enabled {
		return nil, http.StatusForbidden, errors.New("node disabled")
	}

	n.Meta = &NodeMeta{
		Model:        strings.TrimSpace(req.Model),
		OSVersion:    strings.TrimSpace(req.OSVersion),
		KeenloomVer:  strings.TrimSpace(req.KeenloomVer),
		KeenloomPort: req.KeenloomPort,
		NDMSHTTPPort: req.NDMSHTTPPort,
		RemoteAdmin:  req.RemoteAdmin,
		LastCheckin:  time.Now(),
	}
	if len(req.SubnetNames) > 0 {
		n.SubnetNames = req.SubnetNames
	}
	if br := strings.TrimSpace(req.VirtualSourceBridge); br != "" {
		n.VirtualSourceBridge = br
	}

	safeReported := filterSafeSubnets(req.ReportedSubnets, cfg.Hub.LocalSubnets)
	routesChanged := false
	if cfg.Hub.AutoApproveSubnets {
		if !equalStringSlices(n.ApprovedSubnets, safeReported) {
			n.ApprovedSubnets = safeReported
			routesChanged = true
		}
		n.PendingSubnets = nil
	} else {
		// Новые подсети, которых ещё нет в Approved, кладём в Pending.
		approvedSet := toSet(n.ApprovedSubnets)
		var pending []string
		for _, s := range safeReported {
			if !approvedSet[s] {
				pending = append(pending, s)
			}
		}
		n.PendingSubnets = pending
	}

	if vs := strings.TrimSpace(req.VirtualSubnet); vs != "" {
		if canon, _, _, err := ndms.NormalizeNetworkCIDR(vs); err == nil && n.VirtualSubnet != canon {
			n.VirtualSubnet = canon
			routesChanged = true
		}
	}
	if cfg.Hub.WG != nil && cfg.Hub.WG.Pending != nil && req.SyncedTransportVer == cfg.Hub.WG.Pending.Version {
		n.SyncedTransportVer = req.SyncedTransportVer
	}

	_ = m.store.Save(cfg)
	m.logf("входящий check-in от узла %s (%s): model=%s reported=%v virt=%s", n.Name, n.TunnelIP, req.Model, safeReported, n.VirtualSubnet)
	if routesChanged {
		if err := m.applyHubRuntime(ctx); err != nil {
			log.Printf("[hub] applyHubRuntime after checkin(%s): %v", n.ID, err)
		}
	}
	m.publish("hub.node.changed", map[string]any{"nodeId": n.ID})

	var remoteNodeSubnets []string
	var remotePeers []RemotePeerInfo
	if cfg.Hub.AllowSpokeToSpoke && n.AllowSpokeToSpoke && n.Profile == ProfileBidirectional {
		for _, other := range cfg.Hub.Nodes {
			if other.ID == n.ID || !other.Enabled || !other.AllowSpokeToSpoke || other.Profile != ProfileBidirectional {
				continue
			}
			remoteNodeSubnets = append(remoteNodeSubnets, effectiveNodeSubnets(other)...)
			rp := RemotePeerInfo{
				ID:                  other.ID,
				Name:                other.Name,
				TunnelIP:            other.TunnelIP,
				Online:              isNodeMetaOnline(other),
				Subnets:             other.ApprovedSubnets,
				SubnetNames:         other.SubnetNames,
				VirtualSubnet:       other.VirtualSubnet,
				VirtualSourceBridge: other.VirtualSourceBridge,
			}
			if other.Meta != nil {
				rp.Model = other.Meta.Model
				rp.OSVersion = other.Meta.OSVersion
				rp.RemoteAdmin = other.Meta.RemoteAdmin
				rp.KeenloomPort = other.Meta.KeenloomPort
				rp.NDMSHTTPPort = other.Meta.NDMSHTTPPort
			}
			remotePeers = append(remotePeers, rp)
		}
	}

	var hubModel, hubOS string
	if info := m.cachedRouterInfo(ctx); info.Model != "" || info.Release != "" {
		hubModel = info.Model
		hubOS = info.Release
	}
	var hubKLPort, hubNDMSPort int
	if m.pctx.Settings != nil {
		hubKLPort = m.pctx.Settings.Get().ListenPort
	}
	hubNDMSPort = m.cachedNDMSHTTPPort(ctx)
	hubVirt := ""
	if m.resolvePrimaryHubLAN(ctx, cfg.Hub) != "" {
		hubVirt = DeriveHubVirtualSubnet(cfg.Hub.HubSubnet)
	}

	var pendingTr *PendingTransport
	if cfg.Hub.WG != nil && cfg.Hub.WG.Pending != nil {
		pendingTr = cfg.Hub.WG.Pending
	}
	return &CheckinResponse{
		OK:                true,
		HubName:           cfg.Hub.Name,
		HubModel:          hubModel,
		HubOSVersion:      hubOS,
		HubKeenloomPort:   hubKLPort,
		HubNDMSHTTPPort:   hubNDMSPort,
		Profile:           n.Profile,
		AllowSpokeToSpoke: cfg.Hub.AllowSpokeToSpoke && n.AllowSpokeToSpoke,
		HubSubnets:        cfg.Hub.LocalSubnets,
		HubSubnetNames:    m.collectLANSubnetNames(ctx),
		HubVirtualSubnet:  hubVirt,
		RemoteNodeSubnets: remoteNodeSubnets,
		RemotePeers:       remotePeers,
		ApprovedSubnets:   n.ApprovedSubnets,
		PendingSubnets:    n.PendingSubnets,
		VirtualSubnet:     n.VirtualSubnet,
		PendingTransport:  pendingTr,
	}, http.StatusOK, nil
}

// handleGoodbye обрабатывает штатное отключение/паузу узла — мгновенно переводит узел в «Оффлайн».
func (m *Manager) handleGoodbye(_ context.Context, token string) (int, error) {
	cfg := m.store.Get()
	if cfg.Role != RoleHub || cfg.Hub == nil {
		return http.StatusServiceUnavailable, ErrNotConfigured
	}
	idx := -1
	for i := range cfg.Hub.Nodes {
		if constantTimeEqual(cfg.Hub.Nodes[i].Token, token) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return http.StatusUnauthorized, errors.New("invalid node token")
	}
	n := &cfg.Hub.Nodes[idx]
	if n.Meta == nil {
		n.Meta = &NodeMeta{}
	}
	n.Meta.LastCheckin = time.Time{}
	n.Meta.DisconnectedAt = time.Now()
	_ = m.store.Save(cfg)
	m.logf("узел %s (%s) отключился (goodbye)", n.Name, n.TunnelIP)
	m.publish("hub.node.changed", map[string]any{"nodeId": n.ID})
	return http.StatusOK, nil
}

// --- Статус и подсказки для Web UI ---

type HubStatusView struct {
	Role               string             `json:"role"`
	HasWireGuard       bool               `json:"hasWireGuard"`
	LocalSubnets       []ndms.IfaceSubnet `json:"localSubnets"`
	Hub                *HubPublicView     `json:"hub,omitempty"`
	Spoke              *SpokePublicView   `json:"spoke,omitempty"`
}

type HubPublicView struct {
	Name               string             `json:"name"`
	ExternalHost       string             `json:"externalHost"`
	HubSubnet          string             `json:"hubSubnet"`
	ControlPort        int                `json:"controlPort"`
	LocalSubnets       []string           `json:"localSubnets"`
	AutoApproveSubnets bool               `json:"autoApproveSubnets"`
	AllowSpokeToSpoke  bool               `json:"allowSpokeToSpoke"`
	WGEnabled          bool               `json:"wgEnabled"`
	WGIface            string             `json:"wgIface,omitempty"`
	WGListenPort       int                `json:"wgListenPort,omitempty"`
	WGPublicKey        string             `json:"wgPublicKey,omitempty"`
	WGASCEnabled       bool               `json:"wgAscEnabled"`
	HasSavedASC        bool               `json:"hasSavedAsc"`
	WGASC              *ndms.WireGuardASC `json:"wgAsc,omitempty"`
	WGSavedASC         *ndms.WireGuardASC `json:"wgSavedAsc,omitempty"`
	PendingTransport   *PendingTransport  `json:"pendingTransport,omitempty"`
	Nodes              []NodeRuntimeView  `json:"nodes"`
}

type SpokePublicView struct {
	Enabled           bool              `json:"enabled"`
	HubName           string            `json:"hubName"`
	HubHost           string            `json:"hubHost"`
	HubModel          string            `json:"hubModel,omitempty"`
	HubOSVersion      string            `json:"hubOsVersion,omitempty"`
	HubKeenloomPort   int               `json:"hubKeenloomPort,omitempty"`
	HubNDMSHTTPPort   int               `json:"hubNdmsHttpPort,omitempty"`
	ViaExitIface      string            `json:"viaExitIface,omitempty"`
	ViaExitName       string            `json:"viaExitName,omitempty"`
	EndpointOverride  string            `json:"endpointOverride,omitempty"`
	Transport         string            `json:"transport"`
	Port              int               `json:"port"`
	HubTunIP          string            `json:"hubTunIp"`
	NodeTunIP         string            `json:"nodeTunIp"`
	Profile           string            `json:"profile"`
	AllowRemoteAdmin  bool              `json:"allowRemoteAdmin"`
	AllowSpokeToSpoke bool              `json:"allowSpokeToSpoke"`
	LocalSubnets      []string          `json:"localSubnets"`
	HubSubnets        []string          `json:"hubSubnets"`
	HubSubnetNames    map[string]string `json:"hubSubnetNames,omitempty"`
	HubVirtualSubnet  string            `json:"hubVirtualSubnet,omitempty"`
	RemoteNodeSubnets []string          `json:"remoteNodeSubnets"`
	RemotePeers       []RemotePeerInfo  `json:"remotePeers,omitempty"`
	VirtualSubnet     string            `json:"virtualSubnet,omitempty"`
	NDMSIface         string             `json:"ndmsIface,omitempty"`
	ASC               *ndms.WireGuardASC `json:"asc,omitempty"`
	PendingTransport  *PendingTransport  `json:"pendingTransport,omitempty"`
	Online            bool               `json:"online"`
	LastCheckin       time.Time         `json:"lastCheckin,omitempty"`
	LastError         string            `json:"lastError,omitempty"`
}

func (m *Manager) GetStatus(ctx context.Context) HubStatusView {
	cfg := m.store.Get()
	view := HubStatusView{
		Role:         cfg.Role,
		HasWireGuard: true,
	}
	// Проверяем наличие компонента WireGuard только до первичной настройки,
	// а список LAN-подсетей берём из 5-минутного кэша (без лишних /show/interface в ndm).
	if cfg.Role == RoleNone && m.pctx.OpkgTun != nil {
		view.HasWireGuard = m.pctx.OpkgTun.HasWireGuardComponent(ctx)
	}
	view.LocalSubnets = m.cachedLAN(ctx)

	if cfg.Role == RoleHub && cfg.Hub != nil {
		h := cfg.Hub
		wgStats := map[string]ndms.WireGuardPeerStats{}
		if h.WG != nil && h.WG.Enabled && h.WG.NDMSIface != "" && m.pctx.OpkgTun != nil {
			if stats, err := m.pctx.OpkgTun.GetWireGuardStatus(ctx, h.WG.NDMSIface); err == nil {
				for _, st := range stats {
					wgStats[st.PublicKey] = st
				}
			}
		}
		nodes := make([]NodeRuntimeView, 0, len(h.Nodes))
		for _, n := range h.Nodes {
			nv := NodeRuntimeView{
				ID:                  n.ID,
				Name:                n.Name,
				Enabled:             n.Enabled,
				Transport:           n.Transport,
				TunnelIP:            n.TunnelIP,
				Profile:             n.Profile,
				AllowSpokeToSpoke:   n.AllowSpokeToSpoke,
				ApprovedSubnets:     n.ApprovedSubnets,
				PendingSubnets:      n.PendingSubnets,
				SubnetNames:         n.SubnetNames,
				VirtualSubnet:       n.VirtualSubnet,
				VirtualSourceBridge: n.VirtualSourceBridge,
				Meta:                n.Meta,
			}
			// Если узел прислал штатный goodbye, игнорируем старый WG handshake до следующего check-in.
			gracefullyDisconnected := n.Meta != nil && !n.Meta.DisconnectedAt.IsZero() && n.Meta.LastCheckin.IsZero()
			if st, ok := wgStats[n.WGPublicKey]; ok {
				nv.LastHandshake = st.LastHandshake
				nv.RxBytes = st.RxBytes
				nv.TxBytes = st.TxBytes
				nv.RemoteEndpoint = st.Remote
				if !gracefullyDisconnected {
					nv.Online = st.Online
				}
			}
			if !gracefullyDisconnected && !nv.Online && isNodeMetaOnline(n) {
				nv.Online = true
			}
			if !n.Enabled {
				nv.Online = false
			}
			if h.WG != nil && h.WG.Pending != nil && n.SyncedTransportVer == h.WG.Pending.Version {
				nv.TransportReady = true
			}
			nodes = append(nodes, nv)
		}
		hp := &HubPublicView{
			Name:               h.Name,
			ExternalHost:       h.ExternalHost,
			HubSubnet:          h.HubSubnet,
			ControlPort:        h.ControlPort,
			LocalSubnets:       h.LocalSubnets,
			AutoApproveSubnets: h.AutoApproveSubnets,
			AllowSpokeToSpoke:  h.AllowSpokeToSpoke,
			Nodes:              nodes,
		}
		if h.WG != nil {
			hp.WGEnabled = h.WG.Enabled
			hp.WGIface = h.WG.NDMSIface
			hp.WGListenPort = h.WG.ListenPort
			hp.WGPublicKey = h.WG.PublicKey
			hp.WGASCEnabled = h.WG.IsASCEnabled()
			hp.HasSavedASC = h.WG.ASC.IsSet()
			hp.WGASC = h.WG.EffectiveASC()
			hp.WGSavedASC = h.WG.ASC
			hp.PendingTransport = h.WG.Pending
		}
		view.Hub = hp
	} else if cfg.Role == RoleSpoke && cfg.Spoke != nil {
		sp := cfg.Spoke
		enabled := sp.IsEnabled()
		m.mu.Lock()
		lastCheckin := m.lastSpokeCheckin
		lastErr := m.lastSpokeErr
		m.mu.Unlock()

		online := false
		if enabled {
			online = !lastCheckin.IsZero() && time.Since(lastCheckin) < 150*time.Second
			if !online && sp.Transport == TransportNDMSWG && sp.NDMSIface != "" && m.pctx.OpkgTun != nil {
				if stats, err := m.pctx.OpkgTun.GetWireGuardStatus(ctx, sp.NDMSIface); err == nil && len(stats) > 0 {
					online = stats[0].Online
				}
			}
		}
		view.Spoke = &SpokePublicView{
			Enabled:           enabled,
			HubName:           sp.HubName,
			HubHost:           sp.HubHost,
			HubModel:          sp.HubModel,
			HubOSVersion:      sp.HubOSVersion,
			HubKeenloomPort:   sp.HubKeenloomPort,
			HubNDMSHTTPPort:   sp.HubNDMSHTTPPort,
			ViaExitIface:      sp.ViaExitIface,
			ViaExitName:       sp.ViaExitName,
			EndpointOverride:  sp.EndpointOverride,
			Transport:         sp.Transport,
			Port:              sp.Port,
			HubTunIP:          sp.HubTunIP,
			NodeTunIP:         sp.NodeTunIP,
			Profile:           sp.Profile,
			AllowRemoteAdmin:  sp.AllowRemoteAdmin,
			AllowSpokeToSpoke: sp.AllowSpokeToSpoke,
			LocalSubnets:      sp.LocalSubnets,
			HubSubnets:        sp.HubSubnets,
			HubSubnetNames:    sp.HubSubnetNames,
			HubVirtualSubnet:  sp.HubVirtualSubnet,
			RemoteNodeSubnets: sp.RemoteNodeSubnets,
			RemotePeers:       sp.RemotePeers,
			VirtualSubnet:     sp.VirtualSubnet,
			NDMSIface:         sp.NDMSIface,
			ASC:               sp.ASC,
			PendingTransport:  sp.PendingTransport,
			Online:            online,
			LastCheckin:       lastCheckin,
			LastError:         lastErr,
		}
	}
	return view
}

type SuggestView struct {
	ExternalHost string             `json:"externalHost"`
	HubSubnet    string             `json:"hubSubnet"`
	WGPort       int                `json:"wgPort"`
	ControlPort  int                `json:"controlPort"`
	HasWireGuard bool               `json:"hasWireGuard"`
	LocalSubnets []ndms.IfaceSubnet `json:"localSubnets"`
}

func (m *Manager) Suggest(ctx context.Context) SuggestView {
	res := SuggestView{
		HubSubnet:    DefaultHubSubnet,
		WGPort:       pickFreeUDPPort(DefaultWGPort),
		ControlPort:  pickFreeTCPPort(DefaultControlPort),
		HasWireGuard: true,
	}
	if m.pctx.OpkgTun != nil {
		res.HasWireGuard = m.pctx.OpkgTun.HasWireGuardComponent(ctx)
		if host := m.pctx.OpkgTun.GetKeenDNS(ctx); host != "" {
			res.ExternalHost = host
		} else if wans, err := m.pctx.OpkgTun.ListWANs(ctx); err == nil {
			// Выбираем только публичный IPv4 (приоритет — DefaultGW), никогда не подставляем серые 172.16/10/192.168.
			for _, w := range wans {
				if w.Connected && w.DefaultGW && netctrl.IsPublicIPv4(w.Address) {
					res.ExternalHost = w.Address
					break
				}
			}
			if res.ExternalHost == "" {
				for _, w := range wans {
					if w.Connected && netctrl.IsPublicIPv4(w.Address) {
						res.ExternalHost = w.Address
						break
					}
				}
			}
		}
		if subs, err := m.pctx.OpkgTun.ListInterfaceSubnets(ctx); err == nil {
			var used []string
			for _, s := range subs {
				used = append(used, s.CIDR)
				if isLANInterface(s.Name) {
					res.LocalSubnets = append(res.LocalSubnets, s)
				}
			}
			// Подбираем неконфликтующую /16-базу 10.100..150.0.1/24 (чтобы 10.X.N.0/24 тоже были свободны).
			for second := 100; second < 150; second++ {
				cand16 := fmt.Sprintf("10.%d.0.0/16", second)
				if !overlapsAny(cand16, used) {
					res.HubSubnet = fmt.Sprintf("10.%d.0.1/24", second)
					break
				}
			}
		}
	}
	return res
}

func (m *Manager) Summary() components.RuntimeSummary {
	cfg := m.store.Get()
	switch cfg.Role {
	case RoleHub:
		if cfg.Hub == nil {
			break
		}
		total := len(cfg.Hub.Nodes)
		active := 0
		for _, n := range cfg.Hub.Nodes {
			if isNodeMetaOnline(n) {
				active++
			}
		}
		badge := "Хаб"
		if total > 0 {
			badge = fmt.Sprintf("%d/%d", active, total)
		}
		health := "ok"
		if total == 0 {
			health = "idle"
		}
		return components.RuntimeSummary{
			BadgeText:   badge,
			ActiveCount: active,
			TotalCount:  total,
			Health:      health,
			Counts: map[string]int{
				"nodes":  total,
				"online": active,
			},
		}
	case RoleSpoke:
		enabled := cfg.Spoke != nil && cfg.Spoke.IsEnabled()
		m.mu.Lock()
		ok := enabled && !m.lastSpokeCheckin.IsZero() && time.Since(m.lastSpokeCheckin) < 150*time.Second
		hasErr := enabled && m.lastSpokeErr != ""
		m.mu.Unlock()
		health := "idle"
		active := 0
		if ok {
			health = "ok"
			active = 1
		} else if hasErr {
			health = "degraded"
		}
		return components.RuntimeSummary{
			BadgeText:   "Узел",
			ActiveCount: active,
			TotalCount:  1,
			Health:      health,
		}
	}
	return components.RuntimeSummary{Health: "idle"}
}

func (m *Manager) publish(event string, payload any) {
	if m.pctx.PublishEvent != nil {
		m.pctx.PublishEvent(event, payload)
	}
}

// --- Вспомогательные функции ---

func buildWGHubPeers(h *HubConfig) []ndms.WireGuardPeerSpec {
	var peers []ndms.WireGuardPeerSpec
	for _, n := range h.Nodes {
		if !n.Enabled || n.Transport != TransportNDMSWG || n.WGPublicKey == "" {
			continue
		}
		allowed := []string{n.TunnelIP + "/32"}
		if n.Profile == ProfileHubToSpoke || n.Profile == ProfileBidirectional {
			allowed = append(allowed, effectiveNodeSubnets(n)...)
		}
		peers = append(peers, ndms.WireGuardPeerSpec{
			PublicKey:   n.WGPublicKey,
			Description: n.Name,
			AllowedIPs:  allowed,
		})
	}
	return peers
}

func collectHubRoutesForTransport(h *HubConfig, transport string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range h.Nodes {
		if !n.Enabled || n.Transport != transport {
			continue
		}
		if n.Profile != ProfileHubToSpoke && n.Profile != ProfileBidirectional {
			continue
		}
		for _, s := range effectiveNodeSubnets(n) {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func buildHubFirewallRule(h *HubConfig, id, kernelIface string, udpPort int, extraUDP []int, tcpPort int, transport string) netctrl.HubFirewallRule {
	var peers []netctrl.HubPeerForwardRule
	var allRemote []string
	var masqCIDRs []string
	for _, n := range h.Nodes {
		if !n.Enabled || n.Transport != transport {
			continue
		}
		subs := effectiveNodeSubnets(n)
		peers = append(peers, netctrl.HubPeerForwardRule{
			Subnets:           subs,
			Profile:           n.Profile,
			AllowSpokeToSpoke: n.AllowSpokeToSpoke,
		})
		if n.VirtualSubnet != "" {
			masqCIDRs = append(masqCIDRs, n.VirtualSubnet)
		} else if n.Profile == ProfileHubToSpoke {
			// В одностороннем режиме hub_to_spoke Узел не знает подсеть Хаба в AllowedIPs -> маскарадим в IP Хаба.
			masqCIDRs = append(masqCIDRs, subs...)
		} else {
			allRemote = append(allRemote, subs...)
		}
	}
	return netctrl.HubFirewallRule{
		ID:                id,
		KernelIface:       kernelIface,
		Role:              RoleHub,
		HubSubnet:         h.HubSubnet,
		UDPPort:           udpPort,
		ExtraUDPPorts:     extraUDP,
		TCPPort:           tcpPort,
		ControlPort:       h.ControlPort,
		LocalSubnets:      h.LocalSubnets,
		RemoteSubnets:     allRemote,
		AllowSpokeToSpoke: h.AllowSpokeToSpoke,
		ForwardPeers:      peers,
		MasqueradeToCIDRs: masqCIDRs,
	}
}

func effectiveNodeSubnets(n HubNode) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range n.ApprovedSubnets {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if n.VirtualSubnet != "" && !seen[n.VirtualSubnet] {
		out = append(out, n.VirtualSubnet)
	}
	return out
}

func allocateNextNodeIP(hubSubnet string, nodes []HubNode) (string, error) {
	ip, ipNet, err := net.ParseCIDR(hubSubnet)
	if err != nil || ip.To4() == nil {
		return "", fmt.Errorf("некорректная подсеть Хаба: %s", hubSubnet)
	}
	used := map[string]bool{}
	base := ipNet.IP.To4()
	gw := net.IPv4(base[0], base[1], base[2], 1).String()
	used[gw] = true
	used[ip.To4().String()] = true
	for _, n := range nodes {
		used[n.TunnelIP] = true
	}
	for host := 2; host <= 254; host++ {
		cand := net.IPv4(base[0], base[1], base[2], byte(host))
		if !ipNet.Contains(cand) {
			break
		}
		if !used[cand.String()] {
			return cand.String(), nil
		}
	}
	return "", errors.New("в подсети Хаба не осталось свободных адресов")
}

func findNodeIdx(nodes []HubNode, id string) int {
	for i := range nodes {
		if nodes[i].ID == id {
			return i
		}
	}
	return -1
}

func normalizeCIDRList(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range in {
		canon, _, _, err := ndms.NormalizeNetworkCIDR(raw)
		if err != nil || seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, canon)
	}
	return out
}

func filterSafeSubnets(reported, hubLocal []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range reported {
		if ndms.IsDangerousRouteCIDR(raw) {
			continue
		}
		canon, _, _, err := ndms.NormalizeNetworkCIDR(raw)
		if err != nil || seen[canon] {
			continue
		}
		if overlapsAny(canon, hubLocal) {
			continue
		}
		seen[canon] = true
		out = append(out, canon)
	}
	return out
}

func overlapsAny(cidr string, list []string) bool {
	for _, other := range list {
		if ndms.CIDRsOverlap(cidr, other) {
			return true
		}
	}
	return false
}

func isLANInterface(name string) bool {
	return strings.HasPrefix(name, "Bridge") || strings.HasPrefix(name, "Home") || strings.HasPrefix(name, "Guest")
}

func toSet(in []string) map[string]bool {
	m := make(map[string]bool, len(in))
	for _, s := range in {
		m[s] = true
	}
	return m
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func pickFreeUDPPort(start int) int {
	used := netctrl.ScanSystemPorts()
	for p := start; p < start+200 && p <= 65535; p++ {
		if !used.UDP[p] {
			return p
		}
	}
	return start
}

func pickFreeTCPPort(start int) int {
	used := netctrl.ScanSystemPorts()
	for p := start; p < start+200 && p <= 65535; p++ {
		if !used.TCP[p] {
			return p
		}
	}
	return start
}

// generateDefaultASC генерирует случайный валидный набор параметров обфускации AmneziaWG 1.0
// (совместимый со всеми прошивками KeeneticOS 5.0.x / 5.1.x / 5.2.x).
func generateDefaultASC() *ndms.WireGuardASC {
	jc := randIntRange(3, 6)
	jmin := randIntRange(40, 55)
	jmax := randIntRange(70, 110)
	s1 := randIntRange(15, 120)
	s2 := randIntRange(15, 120)
	for s1+56 == s2 {
		s2 = randIntRange(15, 120)
	}
	usedH := map[int]bool{}
	nextH := func() int {
		for {
			h := randIntRange(5, 2147483647)
			if !usedH[h] {
				usedH[h] = true
				return h
			}
		}
	}
	return &ndms.WireGuardASC{
		Jc:   jc,
		Jmin: jmin,
		Jmax: jmax,
		S1:   s1,
		S2:   s2,
		H1:   nextH(),
		H2:   nextH(),
		H3:   nextH(),
		H4:   nextH(),
	}
}

func randIntRange(minVal, maxVal int) int {
	if maxVal <= minVal {
		return minVal
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maxVal-minVal+1)))
	if err != nil {
		return minVal
	}
	return minVal + int(n.Int64())
}

const ndmsCacheTTL = 5 * time.Minute

func (m *Manager) cachedRouterInfo(ctx context.Context) ndms.RouterInfo {
	if m.pctx.NDMS == nil {
		return ndms.RouterInfo{}
	}
	if cached, ok := m.pctx.NDMS.CachedInfo(); ok {
		return cached
	}
	return m.pctx.NDMS.DetectRouter(ctx)
}

func (m *Manager) cachedLAN(ctx context.Context) []ndms.IfaceSubnet {
	m.mu.Lock()
	if !m.cachedLANAt.IsZero() && time.Since(m.cachedLANAt) < ndmsCacheTTL {
		out := append([]ndms.IfaceSubnet(nil), m.cachedLANSubnets...)
		m.mu.Unlock()
		return out
	}
	m.mu.Unlock()

	if m.pctx.OpkgTun == nil {
		return nil
	}
	subs, err := m.pctx.OpkgTun.ListInterfaceSubnets(ctx)
	if err != nil {
		m.mu.Lock()
		out := append([]ndms.IfaceSubnet(nil), m.cachedLANSubnets...)
		m.mu.Unlock()
		return out
	}
	var lan []ndms.IfaceSubnet
	for _, s := range subs {
		if isLANInterface(s.Name) {
			lan = append(lan, s)
		}
	}
	m.mu.Lock()
	m.cachedLANSubnets = lan
	m.cachedLANAt = time.Now()
	m.mu.Unlock()
	return append([]ndms.IfaceSubnet(nil), lan...)
}

func (m *Manager) cachedNDMSHTTPPort(ctx context.Context) int {
	m.mu.Lock()
	if !m.cachedHTTPPortAt.IsZero() && time.Since(m.cachedHTTPPortAt) < ndmsCacheTTL {
		p := m.cachedHTTPPort
		m.mu.Unlock()
		return p
	}
	m.mu.Unlock()

	if m.pctx.OpkgTun == nil {
		return 0
	}
	if hp, ok := m.pctx.OpkgTun.GetHTTPPort(ctx); ok && hp > 0 {
		m.mu.Lock()
		m.cachedHTTPPort = hp
		m.cachedHTTPPortAt = time.Now()
		m.mu.Unlock()
		return hp
	}
	return 0
}

func (m *Manager) collectLANSubnetNames(ctx context.Context) map[string]string {
	subs := m.cachedLAN(ctx)
	if len(subs) == 0 {
		return nil
	}
	out := make(map[string]string, len(subs))
	for _, s := range subs {
		out[s.CIDR] = s.Name
	}
	return out
}

func (m *Manager) resolvePrimaryHubLAN(ctx context.Context, h *HubConfig) string {
	if h == nil || len(h.LocalSubnets) == 0 {
		return ""
	}
	locSet := toSet(h.LocalSubnets)
	for _, s := range m.cachedLAN(ctx) {
		if s.Name == "Bridge0" && locSet[s.CIDR] {
			return s.CIDR
		}
	}
	return h.LocalSubnets[0]
}

func isNodeMetaOnline(n HubNode) bool {
	if !n.Enabled || n.Meta == nil {
		return false
	}
	if !n.Meta.DisconnectedAt.IsZero() && n.Meta.LastCheckin.IsZero() {
		return false
	}
	return !n.Meta.LastCheckin.IsZero() && time.Since(n.Meta.LastCheckin) < 150*time.Second
}

func equalStringMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func equalRemotePeers(a, b []RemotePeerInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].TunnelIP != b[i].TunnelIP ||
			a[i].Online != b[i].Online || a[i].Model != b[i].Model || a[i].RemoteAdmin != b[i].RemoteAdmin ||
			a[i].KeenloomPort != b[i].KeenloomPort || a[i].NDMSHTTPPort != b[i].NDMSHTTPPort ||
			a[i].VirtualSubnet != b[i].VirtualSubnet || a[i].VirtualSourceBridge != b[i].VirtualSourceBridge ||
			!equalStringSlices(a[i].Subnets, b[i].Subnets) || !equalStringMap(a[i].SubnetNames, b[i].SubnetNames) {
			return false
		}
	}
	return true
}
