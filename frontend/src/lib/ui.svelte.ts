const KEY_SUMMARY = 'keenloom-ui-summary';
const KEY_COLLAPSE = 'keenloom-ui-sidebar-collapsed';
const KEY_MASK_HOSTS = 'keenloom-ui-mask-hosts';

function readBool(key: string, fallback: boolean): boolean {
	try {
		const v = localStorage.getItem(key);
		if (v === '1') return true;
		if (v === '0') return false;
	} catch {
		// ignore
	}
	return fallback;
}

function createUIStore() {
	let showSummary = $state<boolean>(typeof window === 'undefined' ? true : readBool(KEY_SUMMARY, true));
	let sidebarCollapsed = $state<boolean>(typeof window === 'undefined' ? false : readBool(KEY_COLLAPSE, false));
	let maskHosts = $state<boolean>(typeof window === 'undefined' ? false : readBool(KEY_MASK_HOSTS, false));

	function syncDOM() {
		if (typeof document === 'undefined') return;
		document.body.classList.toggle('kl-hide-summary', !showSummary);
		document.body.classList.toggle('kl-mask-hosts', maskHosts);
	}

	function setShowSummary(v: boolean) {
		showSummary = v;
		try {
			localStorage.setItem(KEY_SUMMARY, v ? '1' : '0');
		} catch {
			// ignore
		}
		syncDOM();
	}

	function setSidebarCollapsed(v: boolean) {
		sidebarCollapsed = v;
		try {
			localStorage.setItem(KEY_COLLAPSE, v ? '1' : '0');
		} catch {
			// ignore
		}
	}

	function setMaskHosts(v: boolean) {
		maskHosts = v;
		try {
			localStorage.setItem(KEY_MASK_HOSTS, v ? '1' : '0');
		} catch {
			// ignore
		}
		syncDOM();
	}

	function init() {
		syncDOM();
	}

	return {
		get showSummary() {
			return showSummary;
		},
		get sidebarCollapsed() {
			return sidebarCollapsed;
		},
		get maskHosts() {
			return maskHosts;
		},
		setShowSummary,
		setSidebarCollapsed,
		setMaskHosts,
		init
	};
}

export const ui = createUIStore();
