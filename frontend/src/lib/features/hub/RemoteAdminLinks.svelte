<script lang="ts">
	import type { HubNodeView } from '$lib/api';
	import MoreMenu from '$lib/components/ui/MoreMenu.svelte';
	import { serviceLink } from './services';
	/**
	 * Кнопки быстрого перехода в веб-интерфейсы удалённого роутера (`keenloom ↗` и `Keenetic ↗`).
	 */
	let {
		node,
		ip,
		keenloomPort = 7780,
		ndmsPort = 80,
		targetName = '',
		stretch = false
	}: {
		node?: HubNodeView;
		ip: string;
		keenloomPort?: number;
		ndmsPort?: number;
		targetName?: string;
		stretch?: boolean;
	} = $props();
</script>

<a
	class="kl-btn kl-btn-sm no-underline {stretch ? 'flex-1' : ''}"
	href="http://{ip}:{keenloomPort || 7780}"
	target="_blank"
	rel="noopener noreferrer"
	title={targetName ? `Открыть keenloom на ${targetName}` : 'Открыть keenloom'}
>
	keenloom ↗
</a>
<a
	class="kl-btn kl-btn-sm no-underline {stretch ? 'flex-1' : ''}"
	href="http://{ip}:{ndmsPort || 80}"
	target="_blank"
	rel="noopener noreferrer"
	title={targetName ? `Открыть Keenetic на ${targetName}` : 'Открыть веб-интерфейс Keenetic'}
>
	Keenetic ↗
</a>
{#if node?.services?.length}
	<MoreMenu icon="chevron-down" label="Дополнительные сервисы узла {targetName}" buttonClass="kl-btn kl-btn-sm kl-btn-icon-only">
		{#snippet children(close)}
			{#each node.services as service}
				{@const link = serviceLink(node, service)}
				{#if link.href}
					<a class="kl-more-menu-item no-underline" role="menuitem" href={link.href} target="_blank" rel="noopener noreferrer" onclick={close} title={link.href}>
						<span class="truncate">{service.name}</span> ↗
					</a>
				{:else}
					<button type="button" class="kl-more-menu-item" role="menuitem" disabled>
						<span class="whitespace-normal break-words">{service.name} — {link.error}</span>
					</button>
				{/if}
			{/each}
		{/snippet}
	</MoreMenu>
{/if}
