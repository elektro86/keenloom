<script lang="ts">
	import { app } from '$lib/app.svelte';

	/**
	 * Глобальный Top-Layer контейнер всплывающих уведомлений (popover="manual"),
	 * отображается поверх открытых модальных `<dialog>`.
	 */
	let toastHost = $state<HTMLDivElement | undefined>(undefined);

	$effect(() => {
		const count = app.toasts.length;
		const lastId = count > 0 ? app.toasts[count - 1].id : 0;
		const el = toastHost;
		if (!el || typeof el.showPopover !== 'function') return;
		if (count > 0 && lastId >= 0) {
			try {
				if (el.matches(':popover-open')) {
					el.hidePopover();
				}
				el.showPopover();
			} catch {
				// ignore if detached or unsupported
			}
		} else {
			try {
				if (el.matches(':popover-open')) {
					el.hidePopover();
				}
			} catch {
				// ignore
			}
		}
	});
</script>

<div bind:this={toastHost} popover="manual" class="kl-toast-host" aria-live="polite">
	{#each app.toasts as t (t.id)}
		<div
			class="kl-toast kl-toast-{t.kind}"
			role={t.kind === 'error' ? 'alert' : 'status'}
		>
			<span class="kl-toast-icon" aria-hidden="true">
				{#if t.kind === 'error'}
					<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
						<circle cx="12" cy="12" r="10" />
						<line x1="12" y1="8" x2="12" y2="12" />
						<line x1="12" y1="16" x2="12.01" y2="16" />
					</svg>
				{:else if t.kind === 'success'}
					<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
						<path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" />
						<polyline points="22 4 12 14.01 9 11.01" />
					</svg>
				{:else}
					<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
						<circle cx="12" cy="12" r="10" />
						<line x1="12" y1="16" x2="12" y2="12" />
						<line x1="12" y1="8" x2="12.01" y2="8" />
					</svg>
				{/if}
			</span>
			<span class="flex-1 break-words">{t.text}</span>
			<button
				type="button"
				class="ml-1 opacity-60 hover:opacity-100 cursor-pointer border-0 bg-transparent p-0 text-inherit leading-none text-[16px]"
				aria-label="Закрыть уведомление"
				onclick={() => app.dismissToast(t.id)}
			>
				×
			</button>
		</div>
	{/each}
</div>

<style>
	.kl-toast {
		pointer-events: auto;
		display: flex;
		align-items: flex-start;
		gap: 12px;
		padding: 14px 16px;
		border-radius: var(--radius-md);
		font-size: 14px;
		font-weight: 500;
		line-height: 1.35;
		min-width: 280px;
		max-width: 440px;
		color: var(--text);
		background: var(--surface-2);
		border: 1px solid var(--accent-border);
		border-left: 4px solid var(--accent);
		box-shadow: var(--shadow-md);
	}

	.kl-toast-icon {
		margin-top: 2px;
		flex: none;
		color: var(--accent);
	}

	.kl-toast-error {
		background: color-mix(in srgb, var(--err) 14%, var(--surface-2));
		border-color: color-mix(in srgb, var(--err) 45%, transparent);
		border-left-color: var(--err);
	}
	.kl-toast-error .kl-toast-icon {
		color: var(--err);
	}

	.kl-toast-success {
		background: color-mix(in srgb, var(--ok) 12%, var(--surface-2));
		border-color: color-mix(in srgb, var(--ok) 45%, transparent);
		border-left-color: var(--ok);
	}
	.kl-toast-success .kl-toast-icon {
		color: var(--ok);
	}

	.kl-toast-warn {
		background: color-mix(in srgb, var(--warn) 12%, var(--surface-2));
		border-color: color-mix(in srgb, var(--warn) 45%, transparent);
		border-left-color: var(--warn);
	}
	.kl-toast-warn .kl-toast-icon {
		color: var(--warn);
	}

	@media (max-width: 640px) {
		:global(.kl-toast-host) {
			inset: auto 12px 12px 12px;
			max-width: none;
		}
		.kl-toast {
			min-width: 0;
			width: 100%;
			max-width: none;
		}
	}
</style>
