<script lang="ts">
	import { api } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';

	/**
	 * Модалка ручного импорта учётных данных VK / MAX (JSON MRTT/wdtt-panel, токен или remixsid).
	 */
	let {
		open = $bindable(false),
		onSuccess
	}: {
		open: boolean;
		onSuccess: () => Promise<void> | void;
	} = $props();

	let label = $state('');
	let raw = $state('');
	let busy = $state(false);
	let err = $state('');

	function reset() {
		label = '';
		raw = '';
		err = '';
		busy = false;
	}

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true;
		err = '';
		try {
			const saved = await api.importAccount({ label, rawText: raw });
			open = false;
			reset();
			app.notify(`Аккаунт ${saved.id} добавлен (${saved.status})`, 'success');
			await onSuccess();
		} catch (error) {
			err = getErrorMessage(error, 'Ошибка импорта');
		} finally {
			busy = false;
		}
	}
</script>

<Modal bind:open title="Ручной импорт VK / MAX" width="520px" onclose={reset}>
	<form onsubmit={handleSubmit} class="kl-dialog-form">
		<div class="kl-dialog-body">
			<div class="flex flex-col gap-1">
				<label for="impLabel" class="text-xs font-semibold">Метка аккаунта</label>
				<input id="impLabel" class="kl-input" type="text" placeholder="Например: Основной VK" bind:value={label} />
			</div>
			<div class="flex flex-col gap-1">
				<label for="impRaw" class="text-xs font-semibold">JSON MRTT/wdtt-panel, токен VK (vk1...) или remixsid=...</label>
				<textarea id="impRaw" class="kl-input mono min-h-[92px]" bind:value={raw} required></textarea>
			</div>
			{#if err}
				<div class="text-xs px-3 py-2 rounded-md bg-err-soft text-err" role="alert">{err}</div>
			{/if}
		</div>

		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => (open = false)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
				{busy ? 'Проверка…' : 'Проверить и сохранить'}
			</button>
		</div>
	</form>
</Modal>
