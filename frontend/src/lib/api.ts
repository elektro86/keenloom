export interface AuthStatus {
	authenticated: boolean;
	login?: string;
	expiresIn?: number;
	devMode?: boolean;
	routerModel?: string;
	routerShort?: string;
	hostname?: string;
}

export interface RouterInfo {
	release: string;
	major: number;
	minor: number;
	model: string;
	displayModel?: string;
	normalizedModel: string;
	arch: string;
	supportsOpkgTun: boolean;
	supportsRCIToken: boolean;
	transportMode: string;
}

export interface ExitDescriptor {
	instanceId: string;
	name: string;
	engine: string;
	kind: string;
	kernelIface: string;
	ndmsIface: string;
	localAddr: string;
	mtu: number;
	state: string;
}

export type ComponentCategory = 'tunnels' | 'routing' | 'tools';
export type ComponentState = 'not_installed' | 'installing' | 'active' | 'disabled' | 'error';

export interface ComponentNavItem {
	group: ComponentCategory;
	order: number;
	label: string;
	href: string;
	icon: string;
	matchPrefixes: string[];
}

export interface ComponentSummary {
	badgeText?: string;
	updateCount?: number;
	activeCount: number;
	totalCount: number;
	health: string;
	counts?: Record<string, number>;
}

export interface ComponentInfo {
	id: string;
	name: string;
	description: string;
	category: ComponentCategory;
	status: string;
	badge?: string;
	requiresOsMajor?: number;
	dependencies?: string[];
	artifactIds?: string[];
	nav?: ComponentNavItem;
	state: ComponentState;
	installed: boolean;
	enabled: boolean;
	installedAt?: string;
	lastError?: string;
	cores?: CoreStatus[];
	summary?: ComponentSummary;
}

export interface SystemInfo {
	version: string;
	commit: string;
	buildDate: string;
	buildBranch?: string;
	hostname: string;
	goArch: string;
	goOS: string;
	entwareArch?: string;
	kernelRelease?: string;
	uptimeSec: number;
	memTotalMB: number;
	memFreeMB: number;
	appAllocMB: number;
	ndmsReady: boolean;
	osSupported: boolean;
	router: RouterInfo;
	opkgTunMax: number;
	hooksInstalled: boolean;
	exits: ExitDescriptor[] | null;
	listenPort: number;
	updateBranch?: string;
	effectiveCoresManifestUrl?: string;
	coresManifestBranchTag?: string;
}

export interface ProcessUsage {
	pid: number;
	component: string;
	role: string;
	name: string;
	cpuPct: number;
	rssMb: number;
}

export interface SystemResources {
	cpuCores: number;
	loadAvg?: number[];
	routerCpuPct: number;
	keenloomCpuPct: number;
	memTotalMb: number;
	memUsedMb: number;
	memFreeMb: number;
	keenloomRssMb: number;
	keenloomRssPct: number;
	processes: ProcessUsage[];
}

export interface AccountMeta {
	id: string;
	provider: 'vk' | 'max';
	label: string;
	status: 'ok' | 'expired' | 'error' | 'unchecked';
	lastError?: string;
	lastChecked?: string;
	createdAt: string;
}

export interface CoreStatus {
	engine: string;
	arch: string;
	installed: boolean;
	version?: string;
	latestVersion?: string;
	updateAvailable: boolean;
	minKeenloomVersion?: string;
	requiresKeenloomUpdate?: boolean;
	notes?: string;
	binaries: string[];
	sizeBytes?: number;
}

export interface ServerUser {
	id: string;
	name: string;
	password: string;
	enabled: boolean;
	maxWorkers: number;
	accountPin?: string;
	vkHash?: string;
}

export type AuthMode = 'server_binding' | 'local_account' | 'vk_teams';

export interface InstanceView {
	id: string;
	name: string;
	role: 'client' | 'server';
	engine: string;
	enabled: boolean;
	ifaceMode: string;
	ndmsIface?: string;
	kernelIface?: string;
	exposeInNdms?: boolean;
	policies?: string[];
	authMode: AuthMode;
	accountIds?: string[];
	provider?: string;
	config: Record<string, unknown>;
	users?: ServerUser[];
	runtime: {
		id: string;
		state: string;
		pid?: number;
		ip?: string;
		mtu?: number;
		lastError?: string;
		uptimeSec?: number;
	};
}

export interface DecodedLink {
	engine: string;
	name: string;
	host: string;
	peerPort: number;
	hasServerBinding: boolean;
	bindingProvider?: string;
	hasMdtt: boolean;
	needsLocalAccount: boolean;
	suggestedAuthMode: AuthMode;
	suggestedClientConf: Record<string, unknown>;
}

export interface UpdateInfo {
	currentVersion: string;
	currentCommit?: string;
	latestVersion: string;
	latestCommit?: string;
	builtAt?: string;
	branch: string;
	source: 'feed' | 'branch';
	arch: string;
	updateAvailable: boolean;
	filename?: string;
	size?: number;
	sha256?: string;
}

export interface BranchInfo {
	name: string;
	slug: string;
	tag?: string;
	commit?: string;
	source: 'feed' | 'branch';
	hasBuild: boolean;
	isDefault?: boolean;
	version?: string;
	publishedAt?: string;
}

export interface UpdateBranchesResponse {
	repo: string;
	activeBranch: string;
	branches: BranchInfo[];
}

export interface PolicyInfo {
	id: string;
	description: string;
	interfaces: string[];
}

export interface Settings {
	listenPort: number;
	feedUrl: string;
	coresManifestUrl: string;
	updateBranch?: string;
	githubRepo?: string;
}

export interface ServerSuggestion {
	name: string;
	engine: 'mrtt' | 'qwdtt';
	udpPort: number;
	wgPort?: number;
	directPort?: number;
	rawPort?: number;
	bindPort?: number;
	subnet: string;
	defaultWorkers: number;
	externalHost?: string;
}

export interface ExternalHostCandidate {
	value: string;
	label: string;
	source: 'wan' | 'keendns' | 'public';
}

export interface ExternalHostInfo {
	recommended: string;
	wanIp: string;
	publicIp: string;
	keendns: string;
	behindNat: boolean;
	candidates: ExternalHostCandidate[];
}

export interface RouterDNSInfo {
	bridgeIp?: string;
	opkgDnsOverride: boolean;
	nameServers?: string[];
	localListeners?: string[];
}

export interface UserPresence {
	online: boolean;
	activeDevices: number;
	downBytes: number;
	upBytes: number;
}

export interface ServerPresence {
	supported: boolean;
	onlineUsers: number;
	users: Record<string, UserPresence>;
}

export interface HubIfaceSubnet {
	name: string;
	description?: string;
	cidr: string;
}

export interface HubWGASC {
	jc?: number;
	jmin?: number;
	jmax?: number;
	s1?: number;
	s2?: number;
	h1?: number;
	h2?: number;
	h3?: number;
	h4?: number;
}

export interface HubNodeMeta {
	model?: string;
	osVersion?: string;
	keenloomVer?: string;
	keenloomPort?: number;
	ndmsHttpPort?: number;
	remoteAdmin: boolean;
	lastCheckin?: string;
}

export interface HubRemotePeerInfo {
	id: string;
	name: string;
	tunnelIp: string;
	model?: string;
	osVersion?: string;
	online: boolean;
	remoteAdmin: boolean;
	keenloomPort?: number;
	ndmsHttpPort?: number;
	subnets?: string[];
	subnetNames?: Record<string, string>;
	virtualSubnet?: string;
	virtualSourceBridge?: string;
}

export interface HubPendingTransport {
	version: string;
	listenPort: number;
	ascEnabled: boolean;
	asc?: HubWGASC;
	createdAt: string;
}

export interface HubNodeView {
	id: string;
	name: string;
	enabled: boolean;
	transport: string;
	tunnelIp: string;
	profile: 'admin_only' | 'hub_to_spoke' | 'bidirectional' | string;
	allowSpokeToSpoke: boolean;
	approvedSubnets?: string[];
	pendingSubnets?: string[];
	subnetNames?: Record<string, string>;
	virtualSubnet?: string;
	virtualSourceBridge?: string;
	meta?: HubNodeMeta;
	online: boolean;
	lastHandshake?: number;
	rxBytes?: number;
	txBytes?: number;
	remoteEndpoint?: string;
	transportReady?: boolean;
}

export interface HubPublicView {
	name: string;
	externalHost: string;
	hubSubnet: string;
	controlPort: number;
	localSubnets: string[];
	autoApproveSubnets: boolean;
	allowSpokeToSpoke: boolean;
	wgEnabled: boolean;
	wgIface?: string;
	wgListenPort?: number;
	wgPublicKey?: string;
	wgAscEnabled?: boolean;
	hasSavedAsc?: boolean;
	wgAsc?: HubWGASC;
	wgSavedAsc?: HubWGASC;
	pendingTransport?: HubPendingTransport;
	nodes: HubNodeView[];
}

export interface HubSpokeView {
	enabled: boolean;
	hubName: string;
	hubHost: string;
	hubModel?: string;
	hubOsVersion?: string;
	hubKeenloomPort?: number;
	hubNdmsHttpPort?: number;
	viaExitIface?: string;
	viaExitName?: string;
	endpointOverride?: string;
	transport: string;
	port: number;
	hubTunIp: string;
	nodeTunIp: string;
	profile: string;
	allowRemoteAdmin: boolean;
	allowSpokeToSpoke: boolean;
	localSubnets: string[];
	hubSubnets: string[];
	hubSubnetNames?: Record<string, string>;
	hubVirtualSubnet?: string;
	remoteNodeSubnets: string[];
	remotePeers?: HubRemotePeerInfo[];
	virtualSubnet?: string;
	ndmsIface?: string;
	asc?: HubWGASC;
	pendingTransport?: HubPendingTransport;
	online: boolean;
	lastCheckin?: string;
	lastError?: string;
}

export interface HubStatusView {
	role: '' | 'hub' | 'spoke' | string;
	hasWireGuard: boolean;
	localSubnets: HubIfaceSubnet[];
	hub?: HubPublicView;
	spoke?: HubSpokeView;
}

export interface HubSuggestView {
	externalHost: string;
	hubSubnet: string;
	wgPort: number;
	controlPort: number;
	hasWireGuard: boolean;
	localSubnets: HubIfaceSubnet[];
}

export interface HubDecodedInvite {
	invite: {
		hubName: string;
		nodeName: string;
		host: string;
		hubLanIp?: string;
		transport: string;
		port: number;
		hubTunIp: string;
		nodeTunIp: string;
		hubSubnets?: string[];
		profile: string;
		asc?: HubWGASC;
	};
	localSubnets: HubIfaceSubnet[];
	conflictingCidrs?: string[];
	hasWireGuard: boolean;
	suggestedSubnets?: string[];
	suggestedVirtualSubnet?: string;
	availableExits?: ExitDescriptor[];
}

export class APIError extends Error {
	status: number;
	code: string;
	retryAfter?: number;

	constructor(status: number, message: string, code = 'ERROR', retryAfter?: number) {
		super(message);
		this.status = status;
		this.code = code;
		this.retryAfter = retryAfter;
	}
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(path, {
		credentials: 'same-origin',
		headers: {
			'Content-Type': 'application/json',
			'X-Requested-With': 'keenloom',
			...(init?.headers ?? {})
		},
		...init
	});
	const body = await res.json().catch(() => ({}));
	if (!res.ok) {
		throw new APIError(
			res.status,
			typeof body.error === 'string' ? body.error : `HTTP ${res.status}`,
			typeof body.code === 'string' ? body.code : 'ERROR',
			typeof body.retryAfter === 'number' ? body.retryAfter : undefined
		);
	}
	return body as T;
}

export const api = {
	authStatus: () => request<AuthStatus>('/api/auth/status'),
	login: (login: string, password: string) =>
		request<{ success: boolean; login: string }>('/api/auth/login', {
			method: 'POST',
			body: JSON.stringify({ login, password })
		}),
	logout: () => request<{ success: boolean }>('/api/auth/logout', { method: 'POST' }),
	systemInfo: () => request<SystemInfo>('/api/system/info'),
	systemResources: () => request<SystemResources>('/api/system/resources'),
	systemLogs: (tail = 200) => request<{ lines: string[] }>(`/api/system/logs?tail=${tail}`),
	detectExternalHost: () => request<ExternalHostInfo>('/api/system/external-host'),
	dnsInfo: () => request<RouterDNSInfo>('/api/system/dns-info'),
	getSettings: () => request<Settings>('/api/settings'),
	patchSettings: (patch: Partial<Settings>) =>
		request<{ settings: Settings; restartRequired: boolean }>('/api/settings', {
			method: 'PATCH',
			body: JSON.stringify(patch)
		}),
	listComponents: () => request<ComponentInfo[]>('/api/components'),
	refreshComponents: () => request<ComponentInfo[]>('/api/components/refresh', { method: 'POST' }),
	installComponent: (id: string, artifacts?: string[]) =>
		request<ComponentInfo>(`/api/components/${encodeURIComponent(id)}/install`, {
			method: 'POST',
			body: JSON.stringify(artifacts ? { artifacts } : {})
		}),
	uninstallComponent: (id: string, purgeData = false) =>
		request<ComponentInfo>(`/api/components/${encodeURIComponent(id)}/uninstall`, {
			method: 'POST',
			body: JSON.stringify({ purgeData })
		}),
	enableComponent: (id: string) =>
		request<ComponentInfo>(`/api/components/${encodeURIComponent(id)}/enable`, { method: 'POST' }),
	disableComponent: (id: string) =>
		request<ComponentInfo>(`/api/components/${encodeURIComponent(id)}/disable`, { method: 'POST' }),
	installComponentArtifact: (id: string, engine: string) =>
		request<unknown>(
			`/api/components/${encodeURIComponent(id)}/artifacts/${encodeURIComponent(engine)}/install`,
			{ method: 'POST' }
		),
	deleteComponentArtifact: (id: string, engine: string) =>
		request<{ success: boolean }>(
			`/api/components/${encodeURIComponent(id)}/artifacts/${encodeURIComponent(engine)}`,
			{ method: 'DELETE' }
		),
	listAccounts: () => request<AccountMeta[]>('/api/modules/vk-turn/accounts'),
	importAccount: (payload: {
		id?: string;
		label?: string;
		token?: string;
		cookies?: string;
		remixsid?: string;
		record?: Record<string, unknown>;
		rawText?: string;
	}) =>
		request<AccountMeta>('/api/modules/vk-turn/accounts/import', {
			method: 'POST',
			body: JSON.stringify(payload)
		}),
	vkQRStart: (payload?: { label?: string; targetId?: string }) =>
		request<{ sessionId: string; authUrl: string; authCode?: string; qrDataUrl: string; expiresAt: number }>(
			'/api/modules/vk-turn/accounts/vk-qr/start',
			{ method: 'POST', body: JSON.stringify(payload ?? {}) }
		),
	vkQRPoll: (sid: string) =>
		request<{ status: string; message?: string; account?: AccountMeta }>(
			`/api/modules/vk-turn/accounts/vk-qr/${encodeURIComponent(sid)}`
		),
	vkQRValidate: (sid: string, code: string) =>
		request<{ status: string; message?: string; account?: AccountMeta }>(
			`/api/modules/vk-turn/accounts/vk-qr/${encodeURIComponent(sid)}/validate`,
			{ method: 'POST', body: JSON.stringify({ code }) }
		),
	testVKTeams: () =>
		request<{ ok: boolean; error?: string; urls?: string[]; expiresAt?: string }>(
			'/api/modules/vk-turn/accounts/vkteams/test',
			{ method: 'POST' }
		),
	checkAccount: (id: string) =>
		request<{ account: AccountMeta; ok: boolean; error?: string; urls?: string[] }>(
			`/api/modules/vk-turn/accounts/${encodeURIComponent(id)}/check`,
			{ method: 'POST' }
		),
	deleteAccount: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/accounts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
	listPolicies: () => request<{ policies: PolicyInfo[]; wans: { id: string; systemName: string }[] }>('/api/ndms/policies'),
	listCores: () => request<CoreStatus[]>('/api/modules/vk-turn/cores'),
	refreshCores: () => request<CoreStatus[]>('/api/modules/vk-turn/cores/refresh', { method: 'POST' }),
	installCore: (engine: string) =>
		request<unknown>(`/api/modules/vk-turn/cores/${encodeURIComponent(engine)}/install`, { method: 'POST' }),
	deleteCore: (engine: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/cores/${encodeURIComponent(engine)}`, { method: 'DELETE' }),
	decodeLink: (link: string) =>
		request<DecodedLink>('/api/modules/vk-turn/links/decode', { method: 'POST', body: JSON.stringify({ link }) }),
	listInstances: () => request<InstanceView[]>('/api/modules/vk-turn/instances'),
	serversPresence: () => request<Record<string, ServerPresence>>('/api/modules/vk-turn/servers/presence'),
	suggestServer: (engine: string) =>
		request<ServerSuggestion>(`/api/modules/vk-turn/instances/suggest?engine=${encodeURIComponent(engine)}`),
	createInstance: (payload: Record<string, unknown>) =>
		request<InstanceView>('/api/modules/vk-turn/instances', { method: 'POST', body: JSON.stringify(payload) }),
	updateInstance: (id: string, payload: Record<string, unknown>) =>
		request<InstanceView>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}`, {
			method: 'PATCH',
			body: JSON.stringify(payload)
		}),
	deleteInstance: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}`, { method: 'DELETE' }),
	startInstance: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/start`, { method: 'POST' }),
	stopInstance: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/stop`, { method: 'POST' }),
	restartInstance: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/restart`, {
			method: 'POST'
		}),
	instanceLogs: (id: string, tail = 200) =>
		request<{ lines: string[] | null }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/logs?tail=${tail}`),
	addServerUser: (id: string, user: { name: string; maxWorkers?: number; accountPin?: string }) =>
		request<ServerUser>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users`, {
			method: 'POST',
			body: JSON.stringify(user)
		}),
	updateServerUser: (id: string, uid: string, patch: { name?: string; maxWorkers?: number; enabled?: boolean }) =>
		request<ServerUser>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}`, {
			method: 'PATCH',
			body: JSON.stringify(patch)
		}),
	rotateServerUserKey: (id: string, uid: string) =>
		request<{ user: ServerUser; link?: string; qrDataUrl?: string; iosLink?: string; iosQrDataUrl?: string; iosLinkLabel?: string }>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}/rotate-key`,
			{ method: 'POST' }
		),
	deleteServerUser: (id: string, uid: string) =>
		request<{ success: boolean }>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}`,
			{ method: 'DELETE' }
		),
	serverUserLink: (id: string, uid: string) =>
		request<{ link: string; qrDataUrl?: string; iosLink?: string; iosQrDataUrl?: string; iosLinkLabel?: string }>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}/link`
		),
	listUpdateBranches: () => request<UpdateBranchesResponse>('/api/system/update/branches'),
	checkSelfUpdate: (branch?: string, cached = false) => {
		const params = new URLSearchParams();
		if (branch) params.set('branch', branch);
		if (cached) params.set('cached', '1');
		const qs = params.toString();
		return request<UpdateInfo>(qs ? `/api/system/update?${qs}` : '/api/system/update');
	},
	updateChangelog: (branch?: string) =>
		request<{ branch: string; markdown: string }>(
			branch
				? `/api/system/update/changelog?branch=${encodeURIComponent(branch)}`
				: '/api/system/update/changelog'
		),
	applySelfUpdate: (opts?: { branch?: string; force?: boolean; saveBranch?: boolean }) =>
		request<{ updated: boolean; version?: string; branch?: string; message: string }>(
			'/api/system/update/apply',
			{
				method: 'POST',
				body: JSON.stringify(opts ?? {})
			}
		),
	restartService: () =>
		request<{ restarting: boolean; message: string }>('/api/system/restart', { method: 'POST' }),
	hubStatus: () => request<HubStatusView>('/api/modules/hub/status'),
	hubLogs: (tail = 200) => request<{ lines: string[] | null }>(`/api/modules/hub/logs?tail=${tail}`),
	hubSuggest: () => request<HubSuggestView>('/api/modules/hub/suggest'),
	hubCreate: (payload: Record<string, unknown>) =>
		request<HubStatusView>('/api/modules/hub/hub', {
			method: 'POST',
			body: JSON.stringify(payload)
		}),
	hubUpdate: (payload: Record<string, unknown>) =>
		request<HubStatusView>('/api/modules/hub/hub', {
			method: 'PATCH',
			body: JSON.stringify(payload)
		}),
	hubDelete: () => request<{ ok: boolean }>('/api/modules/hub/hub', { method: 'DELETE' }),
	hubApplyPendingTransport: () =>
		request<HubStatusView>('/api/modules/hub/hub/transport/apply', { method: 'POST' }),
	hubCancelPendingTransport: () =>
		request<HubStatusView>('/api/modules/hub/hub/transport/cancel', { method: 'POST' }),
	hubAddNode: (payload: { name: string; transport?: string; profile?: string; allowSpokeToSpoke?: boolean }) =>
		request<{ node: HubNodeView; invite: string }>('/api/modules/hub/hub/nodes', {
			method: 'POST',
			body: JSON.stringify(payload)
		}),
	hubUpdateNode: (id: string, payload: Record<string, unknown>) =>
		request<HubNodeView>(`/api/modules/hub/hub/nodes/${encodeURIComponent(id)}`, {
			method: 'PATCH',
			body: JSON.stringify(payload)
		}),
	hubApproveNodeSubnets: (id: string, approve: boolean) =>
		request<{ approvedSubnets?: string[]; pendingSubnets?: string[] }>(
			`/api/modules/hub/hub/nodes/${encodeURIComponent(id)}/approve-subnets`,
			{
				method: 'POST',
				body: JSON.stringify({ approve })
			}
		),
	hubDeleteNode: (id: string) =>
		request<{ ok: boolean }>(`/api/modules/hub/hub/nodes/${encodeURIComponent(id)}`, {
			method: 'DELETE'
		}),
	hubNodeInvite: (id: string) =>
		request<{ invite: string }>(`/api/modules/hub/hub/nodes/${encodeURIComponent(id)}/invite`),
	hubDecodeInvite: (invite: string) =>
		request<HubDecodedInvite>('/api/modules/hub/invite/decode', {
			method: 'POST',
			body: JSON.stringify({ invite })
		}),
	hubConnectSpoke: (payload: {
		invite: string;
		localSubnets?: string[];
		allowRemoteAdmin?: boolean;
		virtualSubnet?: string;
		viaExitIface?: string;
		viaExitName?: string;
		endpointOverride?: string;
	}) =>
		request<HubStatusView>('/api/modules/hub/spoke/connect', {
			method: 'POST',
			body: JSON.stringify(payload)
		}),
	hubUpdateSpoke: (payload: Record<string, unknown>) =>
		request<HubStatusView>('/api/modules/hub/spoke', {
			method: 'PATCH',
			body: JSON.stringify(payload)
		}),
	hubToggleSpoke: (enabled: boolean) =>
		request<HubStatusView>('/api/modules/hub/spoke/toggle', {
			method: 'POST',
			body: JSON.stringify({ enabled })
		}),
	hubDisconnectSpoke: () => request<{ ok: boolean }>('/api/modules/hub/spoke', { method: 'DELETE' }),
	hubTriggerCheckin: () => request<HubStatusView>('/api/modules/hub/spoke/checkin', { method: 'POST' })
};
