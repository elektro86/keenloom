package hub

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/exitreg"
	"github.com/nikpsov/keenloom/internal/ndms"
)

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
