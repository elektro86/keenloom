import { request } from './client';
import type {
	AccountMeta,
	CoreStatus,
	DecodedLink,
	InstanceView,
	ServerPresence,
	ServerSuggestion,
	ServerUser,
	UserLinkResponse
} from './types';

export const vkTurnApi = {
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
	clearInstanceLogs: (id: string) =>
		request<{ success: boolean }>(`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/logs`, { method: 'DELETE' }),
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
		request<{ user: ServerUser } & Partial<UserLinkResponse>>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}/rotate-key`,
			{ method: 'POST' }
		),
	deleteServerUser: (id: string, uid: string) =>
		request<{ success: boolean }>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}`,
			{ method: 'DELETE' }
		),
	serverUserLink: (id: string, uid: string) =>
		request<UserLinkResponse>(
			`/api/modules/vk-turn/instances/${encodeURIComponent(id)}/users/${encodeURIComponent(uid)}/link`
		)
};
