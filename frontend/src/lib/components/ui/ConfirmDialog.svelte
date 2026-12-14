<script lang="ts">
	import { ui } from '$lib/ui.svelte';

	/**
	 * Глобальный хост диалогов подтверждения (замена нативного `window.confirm`).
	 * Монтируется один раз в `+layout.svelte`, вызывается через `await ui.confirm({ ... })`.
	 */
	let dlg: HTMLDialogElement | undefined = $state(undefined);

	const req = $derived(ui.confirmState);

	$effect(() => {
		if (!dlg) return;
		if (req) {
			if (!dlg.open) dlg.showModal();
		} else if (dlg.open) {
			dlg.close();
		}
	});

	function handleCancel() {
		if (ui.confirmState) {
			ui.resolveConfirm(false);
		}
	}

	function handleConfirm() {
		ui.resolveConfirm(true);
	}
</script>

<dialog
	bind:this={dlg}
	class="kl-dialog"
	style="width: min(440px, calc(100vw - 24px));"
	closedby="any"
	onclose={handleCancel}
	onclick={(e) => {
		if (e.target === dlg) handleCancel();
	}}
>
	{#if req}
		<div class="px-5 py-3.5 border-b border-border flex items-center justify-between gap-3">
			<h2 class="text-[16px] font-semibold m-0">{req.title}</h2>
			<button type="button" class="kl-icon-btn" onclick={handleCancel} aria-label="Закрыть">✕</button>
		</div>
		<div class="kl-dialog-body">
			<p class="m-0 text-[13.5px] leading-relaxed whitespace-pre-line text-text">{req.message}</p>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={handleCancel}>{req.cancelLabel}</button>
			<button
				type="button"
				class={req.danger ? 'kl-btn kl-btn-danger' : 'kl-btn kl-btn-primary'}
				onclick={handleConfirm}
			>
				{req.confirmLabel}
			</button>
		</div>
	{/if}
</dialog>
