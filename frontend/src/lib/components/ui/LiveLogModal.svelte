<script lang="ts">
	import { tick } from 'svelte';
	import { app } from '$lib/app.svelte';
	import { copyText } from '$lib/clipboard';
	import { createPoller } from '$lib/utils/async';
	import { getErrorMessage } from '$lib/utils/errors';
	import Modal from './Modal.svelte';

	/**
	 * Унифицированная модалка живого лога (для VK TURN, Hub и системного лога службы).
	 * Поддерживает два режима обновления:
	 * - `sseInstanceId`: подписка на `log.line` через SSE (только пока модалка открыта);
	 * - `pollIntervalMs`: периодический опрос через `createPoller` (с паузой в фоновой вкладке).
	 * Сохраняет позицию скролла, если пользователь прокрутил историю вверх.
	 */
	let {
		open = $bindable(false),
		title,
		statusText = '',
		statusVariant = 'neutral',
		pid,
		fetchLogs,
		clearLogs,
		sseInstanceId,
		pollIntervalMs = 0,
		maxLines = 300,
		emptyText = 'Лог пока пуст.'
	}: {
		open: boolean;
		title: string;
		statusText?: string;
		statusVariant?: 'ok' | 'err' | 'warn' | 'neutral';
		pid?: number;
		clearLogs?: () => Promise<void>;
		fetchLogs: () => Promise<string[]>;
		sseInstanceId?: string;
		pollIntervalMs?: number;
		maxLines?: number;
		emptyText?: string;
	} = $props();

	let dialogEl: HTMLDialogElement | undefined = $state(undefined);
	let preEl: HTMLPreElement | undefined = $state(undefined);
	let lines = $state<string[]>([]);
	let loading = $state(false);
	let copied = $state(false);
	let copiedTimer: ReturnType<typeof setTimeout> | null = null;

	const logText = $derived(lines.join('\n'));

	function isNearBottom(): boolean {
		if (!preEl) return true;
		return preEl.scrollHeight - preEl.scrollTop - preEl.clientHeight < 48;
	}

	async function scrollToBottomIfNeeded(force = false) {
		const shouldScroll = force || isNearBottom();
		await tick();
		if (shouldScroll && preEl) {
			preEl.scrollTop = preEl.scrollHeight;
		}
	}

	let generation = 0;

	async function clearHistory() {
		if (!clearLogs) {
			lines = [];
			return;
		}
		const current = generation;
		loading = true;
		try {
			await clearLogs();
			if (generation !== current) return;
			lines = [];
			await refresh();
		} catch (e) {
			if (generation === current) app.notifyError(getErrorMessage(e, 'Не удалось очистить журнал'));
		} finally {
			if (generation === current) loading = false;
		}
	}

	async function refresh(silent = false) {
		const current = generation;
		if (!silent) loading = true;
		try {
			const next = await fetchLogs();
			if (generation !== current) return;
			lines = next.slice(-maxLines);
			await scrollToBottomIfNeeded(!silent);
		} catch (e) {
			if (!silent) {
				app.notifyError(getErrorMessage(e, 'Не удалось загрузить лог'));
			}
		} finally {
			if (!silent && current === generation) loading = false;
		}
	}

	async function handleCopy() {
		if (!logText) return;
		const ok = await copyText(logText, dialogEl);
		if (!ok) {
			app.notifyError('Не удалось скопировать лог');
			return;
		}
		copied = true;
		if (copiedTimer) clearTimeout(copiedTimer);
		copiedTimer = setTimeout(() => {
			copied = false;
			copiedTimer = null;
		}, 1800);
	}

	$effect(() => {
		if (!open) return;

		void refresh(false);

		let unsubSSE: (() => void) | undefined;
		if (sseInstanceId) {
			const targetId = sseInstanceId;
			unsubSSE = app.onSSE('log.line', (raw) => {
				const d = raw as { instanceId?: string; id?: string; ts?: string; line?: string } | null;
				const msgId = d?.instanceId ?? d?.id;
				if (!d || msgId !== targetId || typeof d.line !== 'string') return;
				const formatted = d.ts ? `${d.ts} ${d.line}` : d.line;
				const stick = isNearBottom();
				const next = lines.length >= maxLines ? [...lines.slice(-(maxLines - 1)), formatted] : [...lines, formatted];
				lines = next;
				if (stick) {
					void tick().then(() => {
						if (preEl) preEl.scrollTop = preEl.scrollHeight;
					});
				}
			});
		}

		const poller = pollIntervalMs > 0 ? createPoller(() => refresh(true), pollIntervalMs) : null;
		poller?.start();

		return () => {
			generation++;
			unsubSSE?.();
			poller?.stop();
			if (copiedTimer) {
				clearTimeout(copiedTimer);
				copiedTimer = null;
			}
		};
	});

	const badgeClass = $derived(
		statusVariant === 'ok'
			? 'kl-badge kl-badge-ok'
			: statusVariant === 'err'
				? 'kl-badge kl-badge-err'
				: statusVariant === 'warn'
					? 'kl-badge kl-badge-warn'
					: 'kl-badge'
	);
</script>

<Modal bind:open bind:dialogEl {title} width="820px">
	{#snippet headerExtra()}
		{#if statusText}
			<span class={badgeClass}>{statusText}</span>
		{/if}
		{#if pid}
			<span class="kl-badge mono">PID {pid}</span>
		{/if}
	{/snippet}

	<div class="kl-dialog-body">
		{#if loading && lines.length === 0}
			<div class="text-[13px] text-muted py-6 text-center">Загрузка лога…</div>
		{:else if lines.length === 0}
			<div class="text-[13px] text-muted py-6 text-center">{emptyText}</div>
		{:else}
			<pre
				bind:this={preEl}
				class="mono m-0 p-3.5 rounded-lg border border-border bg-code text-[12px] leading-relaxed overflow-auto max-h-[60dvh] whitespace-pre-wrap break-words"
			>{logText}</pre>
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex items-center gap-2">
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => void refresh(false)} disabled={loading}>
				{loading ? 'Обновление…' : 'Обновить'}
			</button>
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => void clearHistory()} disabled={loading || lines.length === 0}>
				Очистить
			</button>
		</div>
		<div class="flex items-center gap-2">
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => void handleCopy()} disabled={lines.length === 0}>
				{copied ? 'Скопировано' : 'Копировать'}
			</button>
			<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={() => (open = false)}>Закрыть</button>
		</div>
	{/snippet}
</Modal>
