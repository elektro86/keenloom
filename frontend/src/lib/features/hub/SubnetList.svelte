<script lang="ts">
	import CopyButton from '$lib/components/ui/CopyButton.svelte';

	/**
	 * Единая сетка отображения доступных подсетей узла/хаба с поддержкой 1:1 виртуальной подсети (xt_NETMAP).
	 */
	let {
		subnets = [],
		virtualSubnet = '',
		conflictSource = '',
		conflictCidrs = []
	}: {
		subnets?: string[];
		virtualSubnet?: string;
		/** Отображается слева от `→ virtualSubnet` в режиме «одна виртуальная подсеть + список обычных». */
		conflictSource?: string;
		/** Если задан список локальных CIDR, конфликтные подсети внутри `subnets` маппятся на `virtualSubnet`. */
		conflictCidrs?: string[];
	} = $props();

	const hasAny = $derived(Boolean(virtualSubnet || subnets.length > 0));
</script>

{#if !hasAny}
	<span class="text-[12px] text-faint">—</span>
{:else}
	<div class="kl-subnet-grid">
		{#if conflictCidrs.length > 0}
			{#each subnets as s (s)}
				{@const isConflict = conflictCidrs.includes(s)}
				{#if isConflict && virtualSubnet}
					<CopyButton value={s} muted class="font-medium" />
					<span class="text-center text-faint">→</span>
					<span>
						<CopyButton value={virtualSubnet} class="font-medium" />
						<span class="text-faint"> вирт.</span>
					</span>
				{:else if !isConflict}
					<CopyButton value={s} class="font-medium" />
					<span></span>
					<span></span>
				{/if}
			{/each}
		{:else}
			{#if virtualSubnet}
				<CopyButton value={conflictSource || 'Лок. сеть'} muted class="font-medium" />
				<span class="text-center text-faint">→</span>
				<span>
					<CopyButton value={virtualSubnet} class="font-medium" />
					<span class="text-faint"> вирт.</span>
				</span>
			{/if}
			{#each subnets as s (s)}
				<CopyButton value={s} class="font-medium" />
				<span></span>
				<span></span>
			{/each}
		{/if}
	</div>
{/if}
