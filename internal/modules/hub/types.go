package hub

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nikpsov/keenloom/internal/ndms"
)

const (
	ModuleID = "hub"

	RoleNone  = ""
	RoleHub   = "hub"
	RoleSpoke = "spoke"

	TransportNDMSWG = "ndms-wg"
	TransportQWDTT  = "qwdtt"
	TransportMRTT   = "mrtt"

	ProfileAdminOnly     = "admin_only"
	ProfileHubToSpoke    = "hub_to_spoke"
	ProfileBidirectional = "bidirectional"

	InviteScheme = "klhub://"

	DefaultHubSubnet   = "10.188.0.1/24"
	DefaultControlPort = 9443
	DefaultWGPort      = 51820
)

// Config — персистентная конфигурация компонента «Хаб» (/opt/etc/keenloom/modules/hub/config.json).
type Config struct {
	Role  string       `json:"role"` // "" | "hub" | "spoke"
	Hub   *HubConfig   `json:"hub,omitempty"`
	Spoke *SpokeConfig `json:"spoke,omitempty"`
}

type HubConfig struct {
	Name               string            `json:"name"`
	ExternalHost       string            `json:"externalHost"`
	HubSubnet          string            `json:"hubSubnet"` // "10.188.0.1/24"
	ControlPort        int               `json:"controlPort"`
	LocalSubnets       []string          `json:"localSubnets,omitempty"`
	AutoApproveSubnets bool              `json:"autoApproveSubnets"`
	AllowSpokeToSpoke  bool              `json:"allowSpokeToSpoke"`
	WG                 *HubWGConfig      `json:"wg,omitempty"`
	VKTurn             *HubVKTurnConfig  `json:"vkTurn,omitempty"`
	Nodes              []HubNode         `json:"nodes,omitempty"`
	AppliedRoutes      map[string][]string `json:"appliedRoutes,omitempty"` // iface -> cidrs
}

type HubWGConfig struct {
	Enabled     bool               `json:"enabled"`
	NDMSIface   string             `json:"ndmsIface,omitempty"`
	KernelIface string             `json:"kernelIface,omitempty"`
	ListenPort  int                `json:"listenPort"`
	PrivateKey  string             `json:"privateKey"`
	PublicKey   string             `json:"publicKey"`
	ASC         *ndms.WireGuardASC `json:"asc,omitempty"`
}

type HubVKTurnConfig struct {
	Enabled     bool     `json:"enabled"`
	Engine      string   `json:"engine"` // "qwdtt" | "mrtt"
	NDMSIface   string   `json:"ndmsIface,omitempty"`
	KernelIface string   `json:"kernelIface,omitempty"`
	Subnet      string   `json:"subnet,omitempty"` // отдельная подсеть, если включены оба транспорта, либо общая
	UDPPort     int      `json:"udpPort"`
	BindPort    int      `json:"bindPort,omitempty"`
	RawPort     int      `json:"rawPort,omitempty"`
	AuthMode    string   `json:"authMode,omitempty"` // "local_account" | "vk_teams"
	AccountIDs  []string `json:"accountIds,omitempty"`
	Provider    string   `json:"provider,omitempty"`
}

type HubNode struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Enabled           bool      `json:"enabled"`
	Transport         string    `json:"transport"` // "ndms-wg" | "qwdtt" | "mrtt"
	TunnelIP          string    `json:"tunnelIp"`  // статический IP, например "10.188.0.2"
	Profile           string    `json:"profile"`   // "admin_only" | "hub_to_spoke" | "bidirectional"
	AllowSpokeToSpoke bool      `json:"allowSpokeToSpoke"`
	Token             string    `json:"token"`
	WGPublicKey       string    `json:"wgPublicKey,omitempty"`
	WGPrivateKey      string    `json:"wgPrivateKey,omitempty"` // хранится для повторной выдачи инвайта
	Password          string    `json:"password,omitempty"`     // для VK TURN
	ApprovedSubnets   []string  `json:"approvedSubnets,omitempty"`
	PendingSubnets    []string  `json:"pendingSubnets,omitempty"`
	VirtualSubnet     string    `json:"virtualSubnet,omitempty"` // 1:1 Prefix NAT при совпадении подсетей
	Meta              *NodeMeta `json:"meta,omitempty"`
}

type NodeMeta struct {
	Model        string    `json:"model,omitempty"`
	OSVersion    string    `json:"osVersion,omitempty"`
	KeenloomVer  string    `json:"keenloomVer,omitempty"`
	KeenloomPort int       `json:"keenloomPort,omitempty"`
	NDMSHTTPPort int       `json:"ndmsHttpPort,omitempty"`
	RemoteAdmin  bool      `json:"remoteAdmin"`
	LastCheckin  time.Time `json:"lastCheckin,omitempty"`
}

type SpokeConfig struct {
	HubName           string             `json:"hubName"`
	HubHost           string             `json:"hubHost"`
	Transport         string             `json:"transport"` // "ndms-wg" | "qwdtt" | "mrtt"
	Port              int                `json:"port"`
	HubTunIP          string             `json:"hubTunIp"`  // "10.188.0.1"
	NodeTunIP         string             `json:"nodeTunIp"` // "10.188.0.2/32"
	CtrlPort          int                `json:"ctrlPort"`
	CtrlPin           string             `json:"ctrlPin"`
	NodeToken         string             `json:"nodeToken"`
	Profile           string             `json:"profile"`
	AllowRemoteAdmin  bool               `json:"allowRemoteAdmin"`
	AllowSpokeToSpoke bool               `json:"allowSpokeToSpoke"`
	LocalSubnets      []string           `json:"localSubnets,omitempty"`
	HubSubnets        []string           `json:"hubSubnets,omitempty"`
	RemoteNodeSubnets []string           `json:"remoteNodeSubnets,omitempty"`
	VirtualSubnet     string             `json:"virtualSubnet,omitempty"`
	NDMSIface         string             `json:"ndmsIface,omitempty"`
	KernelIface       string             `json:"kernelIface,omitempty"`
	WGPrivateKey      string             `json:"wgPrivateKey,omitempty"`
	WGHubPubKey       string             `json:"wgHubPubKey,omitempty"`
	ASC               *ndms.WireGuardASC `json:"asc,omitempty"`
	VKTurn            *SpokeVKTurnConfig `json:"vkTurn,omitempty"`
	AppliedRoutes     []string           `json:"appliedRoutes,omitempty"`
}

type SpokeVKTurnConfig struct {
	Engine     string   `json:"engine"` // "qwdtt" | "mrtt"
	Password   string   `json:"password"`
	RawPort    int      `json:"rawPort,omitempty"`
	BindPort   int      `json:"bindPort,omitempty"`
	BindPin    string   `json:"bindPin,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	AuthMode   string   `json:"authMode,omitempty"` // "vk_teams" | "local_account" | "server_binding"
	AccountIDs []string `json:"accountIds,omitempty"`
	Workers    int      `json:"workers,omitempty"`
}

// InvitePayload — полезная нагрузка ссылки-приглашения `klhub://<base64url(json)>`.
type InvitePayload struct {
	V            int                `json:"v"`
	HubName      string             `json:"hubName"`
	NodeName     string             `json:"nodeName"`
	Host         string             `json:"host"`
	Transport    string             `json:"transport"`
	Port         int                `json:"port"`
	HubTunIP     string             `json:"hubTunIp"`
	NodeTunIP    string             `json:"nodeTunIp"`
	CtrlPort     int                `json:"ctrlPort"`
	CtrlPin      string             `json:"ctrlPin"`
	NodeToken    string             `json:"nodeToken"`
	HubSubnets   []string           `json:"hubSubnets,omitempty"`
	Profile      string             `json:"profile"`
	WGPrivateKey string             `json:"wgPrivateKey,omitempty"`
	WGHubPubKey  string             `json:"wgHubPubKey,omitempty"`
	ASC          *ndms.WireGuardASC `json:"asc,omitempty"`
	VKTurn       *SpokeVKTurnConfig `json:"vkTurn,omitempty"`
}

func EncodeInvite(p InvitePayload) (string, error) {
	p.V = 1
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return InviteScheme + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecodeInvite(raw string) (*InvitePayload, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, InviteScheme) {
		return nil, errors.New("ссылка должна начинаться с klhub://")
	}
	b64 := strings.TrimPrefix(s, InviteScheme)
	data, err := base64.RawURLEncoding.DecodeString(b64)
	if err != nil {
		// Fallback на стандартный base64 с padding.
		data, err = base64.URLEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("некорректная кодировка приглашения: %w", err)
		}
	}
	var p InvitePayload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("некорректный JSON приглашения: %w", err)
	}
	if p.Host == "" || p.HubTunIP == "" || p.NodeTunIP == "" || p.NodeToken == "" {
		return nil, errors.New("в приглашении отсутствуют обязательные поля")
	}
	if p.Transport == "" {
		p.Transport = TransportNDMSWG
	}
	if p.Profile == "" {
		p.Profile = ProfileAdminOnly
	}
	return &p, nil
}

// CheckinRequest — запрос от узла к Control API Хаба.
type CheckinRequest struct {
	Model           string   `json:"model,omitempty"`
	OSVersion       string   `json:"osVersion,omitempty"`
	KeenloomVer     string   `json:"keenloomVer,omitempty"`
	KeenloomPort    int      `json:"keenloomPort,omitempty"`
	NDMSHTTPPort    int      `json:"ndmsHttpPort,omitempty"`
	RemoteAdmin     bool     `json:"remoteAdmin"`
	ReportedSubnets []string `json:"reportedSubnets,omitempty"`
	VirtualSubnet   string   `json:"virtualSubnet,omitempty"`
}

// CheckinResponse — ответ Хаба узлу с актуальными маршрутами и политикой.
type CheckinResponse struct {
	OK                bool     `json:"ok"`
	HubName           string   `json:"hubName"`
	Profile           string   `json:"profile"`
	AllowSpokeToSpoke bool     `json:"allowSpokeToSpoke"`
	HubSubnets        []string `json:"hubSubnets,omitempty"`
	RemoteNodeSubnets []string `json:"remoteNodeSubnets,omitempty"`
	ApprovedSubnets   []string `json:"approvedSubnets,omitempty"`
	PendingSubnets    []string `json:"pendingSubnets,omitempty"`
	VirtualSubnet     string   `json:"virtualSubnet,omitempty"`
}

// NodeRuntimeView — безопасное представление узла для Web UI (без секретов).
type NodeRuntimeView struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Enabled           bool      `json:"enabled"`
	Transport         string    `json:"transport"`
	TunnelIP          string    `json:"tunnelIp"`
	Profile           string    `json:"profile"`
	AllowSpokeToSpoke bool      `json:"allowSpokeToSpoke"`
	ApprovedSubnets   []string  `json:"approvedSubnets,omitempty"`
	PendingSubnets    []string  `json:"pendingSubnets,omitempty"`
	VirtualSubnet     string    `json:"virtualSubnet,omitempty"`
	Meta              *NodeMeta `json:"meta,omitempty"`
	Online            bool      `json:"online"`
	LastHandshake     int64     `json:"lastHandshake,omitempty"`
	RxBytes           int64     `json:"rxBytes,omitempty"`
	TxBytes           int64     `json:"txBytes,omitempty"`
	RemoteEndpoint    string    `json:"remoteEndpoint,omitempty"`
}

func normalizeProfile(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case ProfileHubToSpoke:
		return ProfileHubToSpoke
	case ProfileBidirectional:
		return ProfileBidirectional
	default:
		return ProfileAdminOnly
	}
}
