<script lang="ts">
	import { onDestroy } from 'svelte';
	import { app } from '$lib/app.svelte';
	import { copyText } from '$lib/clipboard';
	import Modal from '$lib/components/ui/Modal.svelte';

	export interface UserLinkModalData {
		title: string;
		primaryLabel: string;
		link: string;
		qrDataUrl: string;
		iosLink: string;
		iosLinkLabel: string;
		iosQrDataUrl: string;
	}

	/**
	 * Модалка выдачи ссылки подключения и QR-кода для пользователя сервера (MRTT / qWDTT / WDTT).
	 */
	let {
		open = $bindable(false),
		data = null
	}: {
		open: boolean;
		data: UserLinkModalData | null;
	} = $props();

	let dialogEl: HTMLDialogElement | undefined = $state(undefined);
	let format = $state<'primary' | 'ios'>('primary');
	let copied = $state(false);
	let resetTimer: ReturnType<typeof setTimeout> | null = null;

	const displayedLink = $derived(format === 'ios' && data?.iosLink ? data.iosLink : (data?.link ?? ''));
	const displayedQR = $derived(format === 'ios' && data?.iosQrDataUrl ? data.iosQrDataUrl : (data?.qrDataUrl ?? ''));

	$effect(() => {
		if (open) {
			format = 'primary';
			copied = false;
		}
	});

	async function handleCopy() {
		const ok = await copyText(displayedLink, dialogEl);
		if (ok) {
			copied = true;
			app.notifySuccess('Ссылка скопирована');
			if (resetTimer) clearTimeout(resetTimer);
			resetTimer = setTimeout(() => {
				copied = false;
				resetTimer = null;
			}, 2000);
		} else {
			app.notifyError('Не удалось скопировать — выделите текст вручную');
		}
	}

	onDestroy(() => {
		if (resetTimer) clearTimeout(resetTimer);
	});
</script>

<Modal bind:open bind:dialogEl title="Ссылка: {data?.title ?? ''}" width="500px">
	<div class="kl-dialog-body">
		{#if data?.iosLink}
			<div class="flex gap-1.5 p-1 rounded-lg border border-border bg-subpanel">
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-1"
					class:is-seg-active={format === 'primary'}
					class:is-seg-idle={format !== 'primary'}
					onclick={() => {
						format = 'primary';
						copied = false;
					}}
				>
					{data.primaryLabel}
				</button>
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-1"
					class:is-seg-active={format === 'ios'}
					class:is-seg-idle={format !== 'ios'}
					onclick={() => {
						format = 'ios';
						copied = false;
					}}
				>
					{data.iosLinkLabel}
				</button>
			</div>
		{/if}

		{#if displayedQR}
			<div class="flex flex-col items-center gap-2">
				<div class="p-3 rounded-lg bg-white border border-border">
					<img src={displayedQR} alt="QR-код ссылки подключения" class="w-[220px] h-[220px] block [image-rendering:pixelated]" />
				</div>
				<span class="kl-hint">Отсканируйте камерой в клиентском приложении</span>
			</div>
		{/if}

		<textarea
			readonly
			rows="3"
			aria-label="Ссылка подключения"
			class="kl-input mono break-all resize-none"
			value={displayedLink}
			onclick={(e) => e.currentTarget.select()}
		></textarea>
	</div>

	{#snippet footer()}
		<button type="button" class="kl-btn" onclick={() => (open = false)}>Закрыть</button>
		<button type="button" class="kl-btn kl-btn-primary" onclick={() => void handleCopy()}>
			{copied ? 'Скопировано ✓' : 'Скопировать ссылку'}
		</button>
	{/snippet}
</Modal>

<style>
	.is-seg-active {
		background: var(--accent-soft);
		color: var(--accent);
		border-color: var(--accent-border);
	}
	.is-seg-idle {
		background: transparent;
		border-color: transparent;
	}
</style>
