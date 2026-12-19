<script lang="ts">
	import type { Snippet } from 'svelte';

	let { loading = false, children }: { loading?: boolean; children: Snippet } = $props();
</script>

<div class="kl-card p-5 text-[14px] text-muted" role="status">
	{#if loading}Загрузка…{:else}{@render children()}{/if}
</div>
