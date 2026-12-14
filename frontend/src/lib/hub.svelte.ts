import {
	api,
	type ExternalHostInfo,
	type HubStatusView,
	type HubSuggestView
} from './api';
import { app } from './app.svelte';

function createHubStore() {
	let status = $state<HubStatusView | null>(null);
	let suggest = $state<HubSuggestView | null>(null);
	let hostInfo = $state<ExternalHostInfo | null>(null);
	let loaded = $state(false);
	let inflight: Promise<void> | null = null;

	async function refresh(): Promise<void> {
		if (inflight) return inflight;
		inflight = (async () => {
			try {
				const st = await api.hubStatus();
				status = st;
				if (!st.role) {
					suggest = await api.hubSuggest();
				}
				loaded = true;
			} finally {
				inflight = null;
			}
		})();
		return inflight;
	}

	async function ensureLoaded(): Promise<void> {
		if (!loaded) {
			await refresh();
			return;
		}
		// Если данные уже в кэше, обновляем тихо в фоне без экрана загрузки.
		void refresh().catch(() => {});
	}

	function setStatus(next: HubStatusView | null) {
		status = next;
		loaded = true;
	}

	function setHostInfo(next: ExternalHostInfo | null) {
		hostInfo = next;
	}

	function reset() {
		status = null;
		suggest = null;
		hostInfo = null;
		loaded = false;
		inflight = null;
	}

	app.onLogout(reset);

	return {
		get status() {
			return status;
		},
		get suggest() {
			return suggest;
		},
		get hostInfo() {
			return hostInfo;
		},
		get loaded() {
			return loaded;
		},
		refresh,
		ensureLoaded,
		setStatus,
		setHostInfo,
		reset
	};
}

export const hubStore = createHubStore();
