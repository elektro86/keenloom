import { api, APIError, type AccountMeta, type InstanceView, type PolicyInfo } from './api';
import { app } from './app.svelte';

function createVKTurnStore() {
	let instances = $state<InstanceView[]>([]);
	let accounts = $state<AccountMeta[]>([]);
	let policies = $state<PolicyInfo[]>([]);
	let loaded = $state(false);
	let loading = $state(false);

	let inflightLoad: Promise<void> | null = null;
	let sseBound = false;

	const clients = $derived(instances.filter((x) => x.role === 'client'));
	const servers = $derived(instances.filter((x) => x.role === 'server'));

	function bindSSEOnce() {
		if (sseBound) return;
		sseBound = true;

		app.onSSE('instance.state', (raw) => {
			const st = raw as Partial<InstanceView['runtime']> | null;
			if (!st || !st.id) {
				if (loaded) void refreshInstances();
				return;
			}
			const idx = instances.findIndex((x) => x.id === st.id);
			if (idx >= 0) {
				const cur = instances[idx];
				instances[idx] = {
					...cur,
					runtime: {
						...cur.runtime,
						...st,
						id: cur.id,
						state: st.state ?? cur.runtime.state
					}
				};
			} else if (loaded) {
				void refreshInstances();
			}
		});

		app.onSSE('account.state', () => {
			if (loaded) void refreshAccounts();
		});
		app.onSSE('account.deleted', () => {
			if (loaded) void refreshAccounts();
		});
	}

	async function loadAll(force = false): Promise<void> {
		bindSSEOnce();
		if (loaded && !force) return;
		if (inflightLoad) return inflightLoad;

		if (!loaded) loading = true;
		inflightLoad = (async () => {
			try {
				const [all, accs, pols] = await Promise.all([
					api.listInstances(),
					api.listAccounts(),
					api.listPolicies()
				]);
				instances = all;
				accounts = accs;
				policies = pols.policies ?? [];
				loaded = true;
			} catch (e) {
				app.notifyError(e instanceof APIError ? e.message : 'Ошибка загрузки данных VK TURN');
			} finally {
				loading = false;
				inflightLoad = null;
			}
		})();
		return inflightLoad;
	}

	async function refreshInstances(): Promise<void> {
		try {
			instances = await api.listInstances();
			loaded = true;
			void app.refreshComponents();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка обновления списка туннелей');
		}
	}

	async function refreshAccounts(): Promise<void> {
		try {
			accounts = await api.listAccounts();
			loaded = true;
			void app.refreshComponents();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка обновления списка аккаунтов');
		}
	}

	function reset() {
		instances = [];
		accounts = [];
		policies = [];
		loaded = false;
		loading = false;
	}

	app.onLogout(reset);

	return {
		get instances() {
			return instances;
		},
		get clients() {
			return clients;
		},
		get servers() {
			return servers;
		},
		get accounts() {
			return accounts;
		},
		get policies() {
			return policies;
		},
		get loaded() {
			return loaded;
		},
		get loading() {
			return loading;
		},
		ensureLoaded: () => loadAll(false),
		refreshAll: () => loadAll(true),
		refreshInstances,
		refreshAccounts,
		reset
	};
}

export const vkTurn = createVKTurnStore();
