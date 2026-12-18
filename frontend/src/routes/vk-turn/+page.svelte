<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { vkTurn } from '$lib/vkturn.svelte';
	import { preferredTab } from '$lib/features/vkturn/navigation';

	onMount(() => {
		let cancelled = false;
		void vkTurn.ensureLoaded().then(() => {
			if (cancelled) return;
			const tab = preferredTab(vkTurn.clients.length, vkTurn.servers.length);
			return goto(`/vk-turn/${tab}`, { replaceState: true });
		});
		return () => { cancelled = true; };
	});
</script>

<p class="text-faint">Загрузка VK TURN…</p>
