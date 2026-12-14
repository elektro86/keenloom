<script lang="ts">
	import { api } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { getErrorMessage } from '$lib/utils/errors';

	/**
	 * Вкладка «Доступ»: настройка порта Web UI.
	 * Защищает локальный ввод `listenPort` от перезаписи фоновым SSE-обновлением `app.settings` (`dirty` флаг)
	 * и явно отображает ошибки сохранения.
	 */
	let listenPort = $state(app.settings?.listenPort ?? 7780);
	let dirty = $state(false);
	let saving = $state(false);
	let errorMsg = $state('');
	let restartNote = $state(false);

	$effect(() => {
		if (app.settings && !dirty) {
			listenPort = app.settings.listenPort;
		}
	});

	async function saveSettings(e: SubmitEvent) {
		e.preventDefault();
		if (saving) return;
		saving = true;
		errorMsg = '';
		restartNote = false;
		try {
			const res = await api.patchSettings({
				listenPort: Number(listenPort)
			});
			app.settings = res.settings;
			dirty = false;
			restartNote = res.restartRequired;
			app.notifySuccess('Настройки сохранены в settings.json');
		} catch (err) {
			errorMsg = getErrorMessage(err, 'Ошибка сохранения');
			app.notifyError(errorMsg);
		} finally {
			saving = false;
		}
	}
</script>

<form onsubmit={saveSettings} class="kl-card p-5 flex flex-col gap-4">
	<div class="flex items-start gap-3">
		<span class="kl-card-icon">
			<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
				<rect x="3" y="11" width="18" height="11" rx="2" />
				<path d="M7 11V7a5 5 0 0 1 10 0v4" />
			</svg>
		</span>
		<div class="min-w-0">
			<h2 class="text-[16px] font-semibold m-0">Веб-интерфейс</h2>
			<p class="text-[13px] m-0 mt-0.5 text-muted">Порт веб-панели на роутере.</p>
		</div>
	</div>

	<div class="pt-3.5 border-t border-border flex items-center justify-between gap-4 flex-wrap">
		<label for="listenPort" class="min-w-0 flex-1">
			<div class="text-[14px] font-medium">Порт Web UI</div>
			<div class="text-[12px] text-muted">По умолчанию 7780 (диапазон 1024–65535)</div>
		</label>
		<input
			id="listenPort"
			class="kl-input mono flex-none !w-[140px]"
			type="number"
			min="1024"
			max="65535"
			bind:value={listenPort}
			oninput={() => (dirty = true)}
			required
		/>
	</div>

	{#if errorMsg}
		<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
			{errorMsg}
		</div>
	{/if}

	{#if restartNote}
		<div class="text-[13px] px-3 py-2 rounded-md bg-warn-soft text-warn">
			Порт изменён — выполните перезапуск службы на вкладке «Общие».
		</div>
	{/if}

	<div class="pt-3.5 border-t border-border flex justify-end">
		<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={saving}>
			{saving ? 'Сохранение…' : 'Сохранить порт'}
		</button>
	</div>
</form>
