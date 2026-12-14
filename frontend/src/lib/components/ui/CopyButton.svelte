<script lang="ts">
	import { app } from '$lib/app.svelte';
	import { copyText } from '$lib/clipboard';

	/**
	 * Инлайн-кнопка копирования значения по клику (IP, подсеть, хост, идентификатор).
	 */
	let {
		value,
		label = '',
		title = '',
		muted = false,
		sensitive = false,
		container = null,
		class: className = ''
	}: {
		value: string;
		label?: string;
		title?: string;
		muted?: boolean;
		/** Размывать значение при включённой настройке «Скрывать внешние адреса». */
		sensitive?: boolean;
		container?: HTMLElement | null;
		class?: string;
	} = $props();

	async function handleCopy() {
		if (!value) return;
		const ok = await copyText(value, container);
		if (ok) {
			app.notifySuccess(`Скопировано: ${value}`);
		} else {
			app.notifyError('Не удалось скопировать');
		}
	}
</script>

<button
	type="button"
	class="kl-copy-inline {className}"
	class:is-muted={muted}
	class:kl-sensitive-host={sensitive}
	title={title || `Нажмите, чтобы скопировать ${value}`}
	onclick={() => void handleCopy()}
>
	{label || value}
</button>
