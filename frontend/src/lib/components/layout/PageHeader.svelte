<script lang="ts">
	/**
	 * Единый заголовок страницы для всех разделов интерфейса.
	 */
	let {
		title,
		subtitle = '',
		badge = ''
	}: {
		title: string;
		subtitle?: string;
		badge?: string;
	} = $props();
</script>

<div class="mb-4">
	<div class="flex items-center gap-2.5 flex-wrap">
		<h1 class="text-[22px] font-bold tracking-tight m-0 leading-tight">{title}</h1>
		{#if badge}
			<span class="kl-badge kl-badge-blue">{badge}</span>
		{/if}
	</div>
	{#if subtitle}
		<p class="text-[13px] m-0 mt-1 text-muted">{subtitle}</p>
	{/if}
</div>
