<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { rememberTab } from '$lib/features/vkturn/navigation';
	import { app } from '$lib/app.svelte';
	import { vkTurn } from '$lib/vkturn.svelte';
	import ComponentGuard from '$lib/components/ComponentGuard.svelte';
	import PageHeader from '$lib/components/layout/PageHeader.svelte';

	let { children } = $props();

	const comp = $derived(app.getComponent('vk-turn'));
	const counts = $derived(comp?.summary?.counts);

	const tabs = $derived([
		{ href: '/vk-turn/clients', label: 'Клиенты', count: vkTurn.loaded ? vkTurn.clients.length : (counts?.clients ?? null) },
		{ href: '/vk-turn/servers', label: 'Серверы', count: vkTurn.loaded ? vkTurn.servers.length : (counts?.servers ?? null) },
		{ href: '/vk-turn/accounts', label: 'Аккаунты', count: vkTurn.loaded ? vkTurn.accounts.length : (counts?.accounts ?? null) }
	]);

	onMount(() => {
		void vkTurn.ensureLoaded();
	});
</script>

<ComponentGuard id="vk-turn" name="VK TURN">
	<PageHeader
		title="VK TURN"
		badge="MRTT + qWDTT"
		subtitle="Управление TURN-туннелями через VK Calls, VK Teams и MAX: клиенты, серверы раздачи и аккаунты. Ядра управляются в «Настройки → Компоненты»."
	/>

	<nav class="kl-tablist" aria-label="Разделы VK TURN">
		{#each tabs as tab (tab.href)}
			{@const active = page.url.pathname === tab.href}
			<a href={tab.href} class="kl-tab" aria-current={active ? 'page' : undefined}
				onclick={(e) => {
					if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) rememberTab(tab.href);
				}}>
				<span>{tab.label}</span>
				{#if tab.count !== null && tab.count !== undefined}
					<span class="kl-tab-count tabular">{tab.count}</span>
				{/if}
			</a>
		{/each}
	</nav>

	{@render children()}
</ComponentGuard>
