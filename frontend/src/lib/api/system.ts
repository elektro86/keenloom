import { request, uploadFormData } from './client';
import type {
	AuthStatus,
	ComponentInfo,
	ExternalHostInfo,
	PolicyInfo,
	RouterDNSInfo,
	Settings,
	SystemInfo,
	SystemResources,
	UpdateBranchesResponse,
	UpdateInfo
} from './types';

export const systemApi = {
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
	listPolicies: () => request<{ policies: PolicyInfo[]; wans: { id: string; systemName: string }[] }>('/api/ndms/policies'),
	restartService: () =>
		request<{ restarting: boolean; message: string }>('/api/system/restart', { method: 'POST' }),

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
	uploadComponentArtifact: (id: string, engine: string, file: File) => {
		const fd = new FormData();
		fd.append('file', file);
		return uploadFormData<unknown>(
			`/api/components/${encodeURIComponent(id)}/artifacts/${encodeURIComponent(engine)}/upload`,
			fd
		);
	},
	deleteComponentArtifact: (id: string, engine: string) =>
		request<{ success: boolean }>(
			`/api/components/${encodeURIComponent(id)}/artifacts/${encodeURIComponent(engine)}`,
			{ method: 'DELETE' }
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
		)
};
