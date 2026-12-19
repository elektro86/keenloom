<script lang="ts">
	import type { Snippet } from 'svelte';
	import InfoTip from '../InfoTip.svelte';

	let { for: controlId, label, hint, children }: {
		for: string;
		label: string;
		hint?: string;
		children: Snippet;
	} = $props();
</script>

<div class="flex flex-col gap-1.5">
	{#if hint}
		<div class="kl-label-row">
			<label for={controlId} class="kl-label">{label}</label>
			<InfoTip text={hint} />
		</div>
	{:else}
		<label for={controlId} class="kl-label">{label}</label>
	{/if}
	{@render children()}
</div>
