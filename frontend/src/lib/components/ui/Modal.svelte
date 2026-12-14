<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * Унифицированная обёртка над нативным `<dialog class="kl-dialog">`.
	 * Управляет `showModal()`/`close()` реактивно через prop `open`, обрабатывает клик по backdrop и `Escape`.
	 */
	let {
		open = $bindable(false),
		title,
		subtitle = '',
		width = '560px',
		top = false,
		dialogEl = $bindable<HTMLDialogElement | undefined>(undefined),
		onclose,
		headerExtra,
		subheader,
		children,
		footer
	}: {
		open: boolean;
		title: string;
		subtitle?: string;
		/** Максимальная ширина диалога (CSS-размер, например `520px`, `680px`, `820px`). */
		width?: string;
		/** Прижать диалог ближе к верхней части экрана (для крупных табовых форм). */
		top?: boolean;
		/** Ссылка на DOM-элемент `<dialog>` (нужна, например, для `copyText(text, dialogEl)`). */
		dialogEl?: HTMLDialogElement | undefined;
		onclose?: () => void;
		headerExtra?: Snippet;
		subheader?: Snippet;
		children: Snippet;
		footer?: Snippet;
	} = $props();

	$effect(() => {
		if (!dialogEl) return;
		if (open) {
			if (!dialogEl.open) {
				dialogEl.showModal();
			}
		} else if (dialogEl.open) {
			dialogEl.close();
		}
	});

	function handleNativeClose() {
		if (open) {
			open = false;
		}
		onclose?.();
	}

	function handleBackdropClick(e: MouseEvent) {
		if (e.target === dialogEl) {
			open = false;
		}
	}
</script>

<dialog
	bind:this={dialogEl}
	class="kl-dialog"
	class:kl-dialog-top={top}
	style="width: min({width}, calc(100vw - 24px));"
	closedby="any"
	onclose={handleNativeClose}
	onclick={handleBackdropClick}
>
	<div class="px-5 py-3.5 border-b border-border flex items-center justify-between gap-3">
		<div class="min-w-0">
			<div class="flex items-center gap-2 flex-wrap">
				<h2 class="text-[16px] font-semibold m-0 truncate">{title}</h2>
				{#if headerExtra}
					{@render headerExtra()}
				{/if}
			</div>
			{#if subtitle}
				<div class="text-[12.5px] text-muted mt-0.5 truncate">{subtitle}</div>
			{/if}
		</div>
		<button
			type="button"
			class="kl-icon-btn"
			onclick={() => (open = false)}
			aria-label="Закрыть"
		>✕</button>
	</div>

	{#if subheader}
		{@render subheader()}
	{/if}

	{@render children()}

	{#if footer}
		<div class="kl-dialog-footer">
			{@render footer()}
		</div>
	{/if}
</dialog>
