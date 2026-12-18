<script lang="ts">
	import { api } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { isCoreInstalled } from './helpers';

	let { engine, role }: { engine: string; role: 'server' | 'client' } = $props();
	let busy = $state(false);
	async function install() {
		busy = true;
		try {
			const core = app.getComponent('vk-turn')?.cores?.find(c => c.engine === engine);
			await api.installComponentArtifact('vk-turn', engine, role);
			await app.refreshComponents();
			if (core?.updateAvailable) app.notify('Ядро обновлено. Перезапустите работающие подключения этого движка.', 'warn');
			else app.notifySuccess('Установка завершена');
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Ошибка установки ядра'));
		} finally {
			busy = false;
		}
	}
</script>

{#if !isCoreInstalled(engine, role)}
	<div class="flex items-center justify-between gap-2 flex-wrap p-3 rounded-lg bg-warn-soft text-warn text-[13px]">
		<span>Для запуска нужен {role === 'client' ? 'клиент' : 'сервер'} {engine.toUpperCase()}.</span>
		<button type="button" class="kl-btn kl-btn-sm" disabled={busy} onclick={install}>
			{busy ? 'Установка…' : 'Установить'}
		</button>
	</div>
{/if}
