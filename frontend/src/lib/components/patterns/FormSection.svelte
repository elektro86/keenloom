<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, action, children }: {
		title: string;
		action?: Snippet;
		children: Snippet;
	} = $props();
</script>

<div class="kl-section">
	<div class="kl-section-head">
		<span class="kl-section-title">{title}</span>
		{@render action?.()}
	</div>
	{@render children()}
</div>
