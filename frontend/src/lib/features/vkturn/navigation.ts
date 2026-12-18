const key = 'keenloom-ui-vk-tab';

export function rememberTab(path: string) {
	try {
		localStorage.setItem(key, path);
	} catch {
		// Browser storage is optional.
	}
}

export function preferredTab(clients: number, servers: number) {
	let last: string | null = null;
	try {
		last = localStorage.getItem(key);
	} catch {
		// Use the instance counts alone.
	}
	if (last === '/vk-turn/accounts') return 'accounts';
	if (servers && (!clients || last === '/vk-turn/servers')) return 'servers';
	return 'clients';
}
