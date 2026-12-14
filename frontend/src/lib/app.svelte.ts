import {
	api,
	type AuthStatus,
	type ComponentCategory,
	type ComponentInfo,
	type Settings,
	type SystemInfo,
	type UpdateInfo
} from './api';

export type ToastKind = 'info' | 'success' | 'error' | 'warn';

export interface ToastItem {
	id: number;
	text: string;
	kind: ToastKind;
}

function capitalizeFirst(raw: string): string {
	const s = raw.trim();
	if (!s) return s;
	return s.charAt(0).toUpperCase() + s.slice(1);
}

export interface NavGroup {
	id: ComponentCategory;
	label: string;
	items: ComponentInfo[];
}

const categoryMeta: { id: ComponentCategory; label: string }[] = [
	{ id: 'tunnels', label: 'Туннели' },
	{ id: 'routing', label: 'Маршрутизация' },
	{ id: 'tools', label: 'Инструменты' }
];

function createAppStore() {
	let authReady = $state(false);
	let auth = $state<AuthStatus>({ authenticated: false });
	let systemInfo = $state<SystemInfo | null>(null);
	let settings = $state<Settings | null>(null);
	let components = $state<ComponentInfo[]>([]);
	let componentsLoaded = $state(false);
	let sseConnected = $state(false);
	let toasts = $state<ToastItem[]>([]);
	let coreProgress = $state<Record<string, number>>({});
	let updateInfo = $state<UpdateInfo | null>(null);

	let es: EventSource | null = null;
	let toastSeq = 0;
	const toastTimers = new Map<number, ReturnType<typeof setTimeout>>();
	let compRefreshTimer: ReturnType<typeof setTimeout> | null = null;
	let updateInitialTimer: ReturnType<typeof setTimeout> | null = null;
	let updateCheckTimer: ReturnType<typeof setInterval> | null = null;
	const sseListeners = new Map<string, Set<(data: unknown) => void>>();
	const attachedSSEEvents = new Set<string>();
	const logoutListeners = new Set<() => void>();

	/**
	 * Регистрирует обработчик сброса модульного стора при выходе из системы.
	 * Позволяет не импортировать модульные сторы напрямую в `+layout.svelte`.
	 */
	function onLogout(handler: () => void): () => void {
		logoutListeners.add(handler);
		return () => {
			logoutListeners.delete(handler);
		};
	}

	function attachEventSourceListener(src: EventSource, event: string) {
		if (attachedSSEEvents.has(event)) return;
		attachedSSEEvents.add(event);
		src.addEventListener(event, (e) => {
			dispatchSSE(event, (e as MessageEvent).data);
		});
	}

	/**
	 * Подписка на именованное SSE-событие (`/api/events`). Возвращает функцию отписки.
	 * Если `EventSource` уже открыт, слушатель доподключается динамически.
	 */
	function onSSE(event: string, handler: (data: unknown) => void): () => void {
		let set = sseListeners.get(event);
		if (!set) {
			set = new Set();
			sseListeners.set(event, set);
		}
		set.add(handler);
		if (es) {
			attachEventSourceListener(es, event);
		}
		return () => {
			set?.delete(handler);
		};
	}

	function dispatchSSE(event: string, rawData: string) {
		const set = sseListeners.get(event);
		if (!set || set.size === 0) return;
		let parsed: unknown = rawData;
		try {
			parsed = JSON.parse(rawData);
		} catch {
			// keep raw string
		}
		for (const fn of set) {
			try {
				fn(parsed);
			} catch {
				// ignore listener errors
			}
		}
	}

	/**
	 * Debounce 250ms для фонового обновления сводки компонентов (счётчики в сайдбаре и вкладках),
	 * чтобы серия быстрых SSE-событий схлопывалась в один запрос.
	 */
	function scheduleRefreshComponents() {
		if (compRefreshTimer) return;
		compRefreshTimer = setTimeout(() => {
			compRefreshTimer = null;
			void refreshComponents();
		}, 250);
	}

	const activeComponents = $derived(components.filter((c) => c.installed && c.enabled));

	const navGroups = $derived.by<NavGroup[]>(() => {
		const groups: NavGroup[] = [];
		for (const meta of categoryMeta) {
			const items = activeComponents
				.filter((c) => c.nav && c.nav.group === meta.id)
				.sort((a, b) => (a.nav?.order ?? 0) - (b.nav?.order ?? 0));
			if (items.length > 0) {
				groups.push({ id: meta.id, label: meta.label, items });
			}
		}
		return groups;
	});

	function getComponent(id: string): ComponentInfo | undefined {
		return components.find((c) => c.id === id);
	}

	function isComponentActive(id: string): boolean {
		const c = getComponent(id);
		return Boolean(c && c.installed && c.enabled);
	}

	function dismissToast(id: number) {
		const timer = toastTimers.get(id);
		if (timer) {
			clearTimeout(timer);
			toastTimers.delete(id);
		}
		toasts = toasts.filter((t) => t.id !== id);
	}

	function notify(text: string, kind: ToastKind = 'info') {
		const id = ++toastSeq;
		const formatted = capitalizeFirst(text);
		toasts = [...toasts, { id, text: formatted, kind }];
		const ttl = kind === 'error' || kind === 'warn' ? 5600 : 3600;
		const timer = setTimeout(() => {
			toastTimers.delete(id);
			toasts = toasts.filter((t) => t.id !== id);
		}, ttl);
		toastTimers.set(id, timer);
	}

	function notifyError(text: string) {
		notify(text, 'error');
	}

	function notifySuccess(text: string) {
		notify(text, 'success');
	}

	function stopUpdatePolling() {
		if (updateInitialTimer) {
			clearTimeout(updateInitialTimer);
			updateInitialTimer = null;
		}
		if (updateCheckTimer) {
			clearInterval(updateCheckTimer);
			updateCheckTimer = null;
		}
	}

	const coreUpdatesCount = $derived.by(() => {
		let count = 0;
		for (const c of components) {
			if (!c.installed || !c.cores) continue;
			for (const core of c.cores) {
				if (core.installed && core.updateAvailable) count++;
			}
		}
		return count;
	});

	async function checkUpdateInBackground() {
		if (!auth.authenticated) return;
		const branch = settings?.updateBranch || 'main';
		const hasInstalledCores = components.some((c) => c.installed && (c.cores?.length ?? 0) > 0);
		const [selfRes, compsRes] = await Promise.allSettled([
			api.checkSelfUpdate(branch, true),
			hasInstalledCores ? api.refreshComponents() : Promise.resolve(null)
		]);

		if (selfRes.status === 'fulfilled') {
			const info = selfRes.value;
			updateInfo = info;
			if (info.updateAvailable && typeof sessionStorage !== 'undefined') {
				const key = `${info.branch}:${info.latestVersion}:${info.latestCommit ?? ''}`;
				if (sessionStorage.getItem('kl_notified_update') !== key) {
					sessionStorage.setItem('kl_notified_update', key);
					notify(
						`Доступно обновление keenloom ${info.latestVersion} — перейдите в «Настройки → Обновления»`,
						'info'
					);
				}
			}
		}

		if (compsRes.status === 'fulfilled' && compsRes.value) {
			components = compsRes.value;
			componentsLoaded = true;
			const outdated: { id: string; label: string; key: string }[] = [];
			for (const c of compsRes.value) {
				if (!c.installed || !c.cores) continue;
				for (const core of c.cores) {
					if (core.installed && core.updateAvailable) {
						const ver = core.latestVersion ? ` (${core.latestVersion})` : '';
						outdated.push({
							id: `${c.id}:${core.engine}`,
							label: `${core.engine.toUpperCase()}${ver}`,
							key: `${c.id}:${core.engine}:${core.latestVersion ?? ''}`
						});
					}
				}
			}
			if (outdated.length > 0 && typeof sessionStorage !== 'undefined') {
				const key = outdated.map((item) => item.key).join('|');
				if (sessionStorage.getItem('kl_notified_cores_update') !== key) {
					sessionStorage.setItem('kl_notified_cores_update', key);
					const msg =
						outdated.length === 1
							? `Доступно обновление ядра ${outdated[0].label} — перейдите в «Настройки → Компоненты»`
							: `Доступны обновления ядер (${outdated.map((o) => o.label).join(', ')}) — перейдите в «Настройки → Компоненты»`;
					notify(msg, 'info');
				}
			}
		}
	}

	function startUpdatePolling() {
		stopUpdatePolling();
		if (typeof window === 'undefined') return;
		updateInitialTimer = setTimeout(() => {
			updateInitialTimer = null;
			void checkUpdateInBackground();
		}, 1200);
		updateCheckTimer = setInterval(() => {
			if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;
			void checkUpdateInBackground();
		}, 2 * 60 * 60 * 1000);
	}

	function disconnectSSE() {
		stopUpdatePolling();
		if (compRefreshTimer) {
			clearTimeout(compRefreshTimer);
			compRefreshTimer = null;
		}
		if (es) {
			es.close();
			es = null;
		}
		attachedSSEEvents.clear();
		sseConnected = false;
	}

	function connectSSE() {
		disconnectSSE();
		if (typeof window === 'undefined') return;
		const src = new EventSource('/api/events');
		src.addEventListener('connected', () => {
			sseConnected = true;
		});
		src.addEventListener('settings.updated', (e) => {
			try {
				settings = JSON.parse((e as MessageEvent).data) as Settings;
			} catch {
				// ignore malformed event
			}
		});
		src.addEventListener('components.changed', (e) => {
			try {
				components = JSON.parse((e as MessageEvent).data) as ComponentInfo[];
				componentsLoaded = true;
			} catch {
				void refreshComponents();
			}
		});
		const onActivity = (evName: string) => (e: Event) => {
			dispatchSSE(evName, (e as MessageEvent).data);
			scheduleRefreshComponents();
		};
		for (const evName of ['instance.state', 'account.state', 'account.deleted', 'hub.updated', 'hub.node.changed']) {
			attachedSSEEvents.add(evName);
			src.addEventListener(evName, onActivity(evName));
		}
		attachedSSEEvents.add('log.line');
		src.addEventListener('log.line', (e) => {
			dispatchSSE('log.line', (e as MessageEvent).data);
		});
		attachedSSEEvents.add('exit.state');
		src.addEventListener('exit.state', (e) => {
			dispatchSSE('exit.state', (e as MessageEvent).data);
			void refreshSystemInfo();
			scheduleRefreshComponents();
		});
		for (const evName of sseListeners.keys()) {
			attachEventSourceListener(src, evName);
		}
		src.addEventListener('core.progress', (e) => {
			try {
				const data = JSON.parse((e as MessageEvent).data) as { engine?: string; percent?: number };
				if (data.engine && typeof data.percent === 'number') {
					if (data.percent >= 100) {
						const next = { ...coreProgress };
						delete next[data.engine];
						coreProgress = next;
					} else {
						coreProgress = { ...coreProgress, [data.engine]: data.percent };
					}
				}
			} catch {
				// ignore
			}
		});
		src.onerror = () => {
			sseConnected = false;
		};
		es = src;
	}

	async function refreshComponents() {
		if (!auth.authenticated) return;
		try {
			components = await api.listComponents();
			componentsLoaded = true;
		} catch {
			// ignore background refresh errors
		}
	}

	async function loadAuthedData() {
		const [info, cfg, comps] = await Promise.all([
			api.systemInfo(),
			api.getSettings(),
			api.listComponents().catch(() => [] as ComponentInfo[])
		]);
		systemInfo = info;
		settings = cfg;
		components = comps;
		componentsLoaded = true;
		connectSSE();
		startUpdatePolling();
	}

	async function bootstrap() {
		try {
			auth = await api.authStatus();
			if (auth.authenticated) {
				await loadAuthedData();
			}
		} catch {
			auth = { authenticated: false };
		} finally {
			authReady = true;
		}
	}

	async function login(loginName: string, password: string) {
		const res = await api.login(loginName, password);
		auth = { authenticated: true, login: res.login };
		await loadAuthedData();
	}

	async function logout() {
		disconnectSSE();
		for (const fn of logoutListeners) {
			try {
				fn();
			} catch {
				// ignore listener errors
			}
		}
		try {
			await api.logout();
		} catch {
			// ignore
		}
		auth = { authenticated: false };
		systemInfo = null;
		settings = null;
		components = [];
		componentsLoaded = false;
		updateInfo = null;
	}

	async function refreshSystemInfo() {
		if (!auth.authenticated) return;
		systemInfo = await api.systemInfo();
	}

	return {
		get authReady() {
			return authReady;
		},
		get auth() {
			return auth;
		},
		get systemInfo() {
			return systemInfo;
		},
		get settings() {
			return settings;
		},
		set settings(v: Settings | null) {
			settings = v;
		},
		get components() {
			return components;
		},
		set components(v: ComponentInfo[]) {
			components = v;
			componentsLoaded = true;
		},
		get componentsLoaded() {
			return componentsLoaded;
		},
		get activeComponents() {
			return activeComponents;
		},
		get navGroups() {
			return navGroups;
		},
		get sseConnected() {
			return sseConnected;
		},
		get toasts() {
			return toasts;
		},
		get coreProgress() {
			return coreProgress;
		},
		get updateInfo() {
			return updateInfo;
		},
		get coreUpdatesCount() {
			return coreUpdatesCount;
		},
		set updateInfo(v: UpdateInfo | null) {
			updateInfo = v;
		},
		getComponent,
		isComponentActive,
		bootstrap,
		login,
		logout,
		refreshSystemInfo,
		refreshComponents,
		checkUpdateInBackground,
		notify,
		notifyError,
		notifySuccess,
		dismissToast,
		disconnectSSE,
		onSSE,
		onLogout
	};
}

export const app = createAppStore();
