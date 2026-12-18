export function expandedList(name: string) {
	const key = 'keenloom-ui-expanded-' + name;
	let ids = $state<string[]>([]);
	try {
		const saved: unknown = JSON.parse(localStorage.getItem(key) ?? '[]');
		if (Array.isArray(saved)) ids = saved.filter((id): id is string => typeof id === 'string');
	} catch {
		// Start collapsed if storage is unavailable or malformed.
	}

	function save(next: string[]) {
		ids = next;
		try {
			localStorage.setItem(key, JSON.stringify(next));
		} catch {
			// Keep the in-memory state.
		}
	}

	return {
		has: (id: string) => ids.includes(id),
		toggle(id: string) {
			save(ids.includes(id) ? ids.filter(item => item !== id) : [...ids, id]);
		},
		retain(valid: Set<string>) {
			const next = ids.filter(id => valid.has(id));
			if (next.length !== ids.length) save(next);
		}
	};
}
