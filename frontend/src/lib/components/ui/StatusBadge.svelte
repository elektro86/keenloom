<script lang="ts">
	/**
	 * Компактный статус-бейдж с цветной точкой.
	 */
	let {
		text,
		variant = 'neutral',
		dot = true,
		class: className = ''
	}: {
		text: string;
		variant?: 'ok' | 'err' | 'warn' | 'blue' | 'teal' | 'neutral';
		dot?: boolean;
		class?: string;
	} = $props();

	const badgeClass = $derived(
		variant === 'ok'
			? 'kl-badge kl-badge-ok'
			: variant === 'err'
				? 'kl-badge kl-badge-err'
				: variant === 'warn'
					? 'kl-badge kl-badge-warn'
					: variant === 'blue'
						? 'kl-badge kl-badge-blue'
						: variant === 'teal'
							? 'kl-badge kl-badge-teal'
							: 'kl-badge'
	);
</script>

<span class="{badgeClass} {className}">
	{#if dot}
		<span class="w-1.5 h-1.5 rounded-full bg-current shrink-0"></span>
	{/if}
	<span>{text}</span>
</span>
