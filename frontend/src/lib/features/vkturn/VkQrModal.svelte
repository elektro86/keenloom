<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { api, type AccountMeta } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { createPoller } from '$lib/utils/async';
	import { getErrorMessage } from '$lib/utils/errors';

	/**
	 * Мастер входа в VK по QR-коду с поддержкой 6-значного OTP-кода.
	 * Использует `createPoller` (защита от наложения запросов) и отменяет фоновые таймеры при закрытии.
	 */
	let {
		open = $bindable(false),
		targetId = undefined,
		initialLabel = '',
		onSuccess
	}: {
		open: boolean;
		targetId?: string;
		initialLabel?: string;
		onSuccess: () => Promise<void> | void;
	} = $props();

	type QRStatus = 'idle' | 'loading' | 'pending' | 'scanned' | 'need_otp' | 'confirmed' | 'declined' | 'expired' | 'error';

	let label = $state('');
	let sessionId = $state('');
	let dataUrl = $state('');
	let authUrl = $state('');
	let status = $state<QRStatus>('idle');
	let message = $state('');
	let otpCode = $state('');
	let otpBusy = $state(false);
	let otpErr = $state('');
	let otpInput: HTMLInputElement | undefined = $state();
	let isMobileBrowser = $state(false);
	let isIOSBrowser = $state(false);

	let sessionSeq = 0;
	let closeTimer: ReturnType<typeof setTimeout> | null = null;

	const poller = createPoller(pollStatus, 2000, { onlyWhenVisible: false });

	function clearTimers() {
		poller.stop();
		if (closeTimer) {
			clearTimeout(closeTimer);
			closeTimer = null;
		}
	}

	async function startSession() {
		clearTimers();
		const seq = ++sessionSeq;
		status = 'loading';
		message = 'Запрос QR-кода у VK…';
		sessionId = '';
		dataUrl = '';
		authUrl = '';
		otpCode = '';
		otpErr = '';
		otpBusy = false;

		try {
			const res = await api.vkQRStart({ label: label.trim() || undefined, targetId });
			// Если модалку закрыли или перезапустили, пока шёл запрос — игнорируем ответ.
			if (seq !== sessionSeq || !open) return;
			sessionId = res.sessionId;
			dataUrl = res.qrDataUrl;
			authUrl = res.authUrl;
			status = 'pending';
			message = 'Отсканируйте QR-код камерой или в приложении VK';
			poller.start();
		} catch (err) {
			if (seq !== sessionSeq || !open) return;
			status = 'error';
			message = getErrorMessage(err, 'Не удалось получить QR-код VK');
		}
	}

	async function handleConfirmed(acc?: AccountMeta) {
		poller.stop();
		status = 'confirmed';
		otpErr = '';
		message = 'Вход в VK подтверждён';
		app.notify(
			acc
				? `VK ${acc.id} добавлен (${acc.status === 'ok' ? 'TURN OK' : acc.lastError || acc.status})`
				: 'Аккаунт VK добавлен',
			'success'
		);
		await onSuccess();
		const seq = sessionSeq;
		closeTimer = setTimeout(() => {
			closeTimer = null;
			if (seq === sessionSeq) open = false;
		}, 700);
	}

	async function pollStatus() {
		if (!sessionId || !open) return;
		const seq = sessionSeq;
		try {
			const res = await api.vkQRPoll(sessionId);
			if (seq !== sessionSeq || !open) return;
			if (res.status === 'pending') {
				status = 'pending';
				message = res.message || '';
			} else if (res.status === 'scanned') {
				status = 'scanned';
				message = res.message || '';
			} else if (res.status === 'need_otp') {
				const enteringOtp = status !== 'need_otp';
				status = 'need_otp';
				if (!otpBusy) {
					message = res.message || 'Введите 6-значный код, который появился в приложении VK';
				}
				if (enteringOtp) {
					await tick();
					otpInput?.focus();
				}
			} else if (res.status === 'confirmed') {
				await handleConfirmed(res.account);
			} else {
				poller.stop();
				status = (res.status as QRStatus) || 'error';
				message = res.message || '';
			}
		} catch (err) {
			if (seq !== sessionSeq || !open) return;
			poller.stop();
			status = 'error';
			message = getErrorMessage(err, 'Ошибка опроса статуса VK');
		}
	}

	async function submitOtp(e: SubmitEvent) {
		e.preventDefault();
		if (!sessionId || otpBusy) return;
		const clean = otpCode.replace(/\D/g, '');
		if (clean.length < 6) {
			otpErr = 'Введите все 6 цифр кода из приложения VK';
			return;
		}
		otpBusy = true;
		otpErr = '';
		message = 'Проверка кода в VK…';
		try {
			const res = await api.vkQRValidate(sessionId, clean);
			if (res.status === 'confirmed') {
				await handleConfirmed(res.account);
				return;
			}
			if (res.status === 'ok') {
				message = res.message || 'Код принят — завершаем вход в VK…';
				void poller.trigger();
				return;
			}
			if (res.status === 'incorrect') {
				otpErr = res.message || 'Неверный код — проверьте цифры в приложении VK';
				otpCode = '';
				message = 'Введите 6-значный код, который появился в приложении VK';
				await tick();
				otpInput?.focus();
				return;
			}
			poller.stop();
			status = res.status === 'expired' ? 'expired' : 'error';
			message = res.message || 'Не удалось подтвердить код';
		} catch (err) {
			otpErr = getErrorMessage(err, 'Ошибка отправки кода в VK');
		} finally {
			otpBusy = false;
		}
	}

	function mobileVKAppUrl(rawUrl: string): string {
		if (!rawUrl) return '';
		if (isIOSBrowser) {
			// Официальный deep-link формат VK ID для iOS: vk://id.vk.ru/code_auth?auth_code=...
			return rawUrl
				.replace(/^https?:\/\//i, 'vk://')
				.replace('qr.vk.', 'id.vk.')
				.replace('/ca?', '/code_auth?')
				.replace('?q=', '?auth_code=')
				.replace('&q=', '&auth_code=');
		}
		return rawUrl;
	}

	const statusBannerClass = $derived(
		status === 'confirmed'
			? 'bg-ok-soft text-ok'
			: status === 'scanned' || status === 'need_otp'
				? 'bg-accent-soft text-accent'
				: status === 'error' || status === 'declined' || status === 'expired'
					? 'bg-err-soft text-err'
					: 'bg-surface-2 text-text'
	);

	$effect(() => {
		if (open) {
			label = initialLabel;
			void startSession();
		} else {
			sessionSeq++;
			clearTimers();
		}
	});

	onMount(() => {
		const ua = navigator.userAgent || '';
		isIOSBrowser = /iPhone|iPad|iPod/i.test(ua);
		isMobileBrowser = /Android|iPhone|iPad|iPod|Mobile/i.test(ua);
	});

	onDestroy(clearTimers);
</script>

<Modal bind:open title="Вход в VK по QR-коду" width="420px" onclose={clearTimers}>
	<div class="kl-dialog-body items-center text-center">
		{#if !targetId}
			<div class="w-full flex flex-col gap-1 text-left">
				<label for="qrLabelInput" class="text-xs font-semibold">Метка аккаунта (опционально)</label>
				<input id="qrLabelInput" class="kl-input" type="text" placeholder="Например: Основной VK" bind:value={label} />
			</div>
		{/if}

		{#if status === 'need_otp'}
			<form onsubmit={submitOtp} class="w-full flex flex-col gap-3 text-left">
				<div class="flex flex-col gap-1.5">
					<label for="qrOtpInput" class="text-[14px] font-semibold">Код подтверждения с телефона</label>
					<p id="qrOtpHint" class="text-[13px] m-0 text-muted">
						Введите 6-значный код, который отобразился в приложении VK после сканирования QR-кода.
					</p>
					<input
						bind:this={otpInput}
						id="qrOtpInput"
						name="otp"
						type="text"
						inputmode="numeric"
						autocomplete="one-time-code"
						pattern={'\\d{6}'}
						maxlength="6"
						placeholder="000000"
						aria-describedby="qrOtpHint"
						required
						disabled={otpBusy}
						class="kl-input mono text-center text-[1.35rem] tracking-[0.35em] min-h-[48px] pl-4"
						value={otpCode}
						oninput={(e) => {
							otpCode = e.currentTarget.value.replace(/\D/g, '').slice(0, 6);
							if (otpErr) otpErr = '';
						}}
					/>
				</div>
				{#if otpErr}
					<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
						{otpErr}
					</div>
				{/if}
				<button
					type="submit"
					class="kl-btn kl-btn-primary w-full"
					disabled={otpBusy || otpCode.replace(/\D/g, '').length < 6}
				>
					{otpBusy ? 'Проверка кода…' : 'Подтвердить вход'}
				</button>
			</form>
		{:else if dataUrl}
			<div class="p-3 rounded-lg bg-white border border-border">
				<img src={dataUrl} alt="VK QR код для входа" class="w-56 h-56 block" />
			</div>
		{:else if status === 'loading'}
			<div class="w-56 h-56 rounded-lg border border-border flex items-center justify-center text-xs text-muted">
				Загрузка QR…
			</div>
		{/if}

		<div class="text-[13px] px-3 py-2 rounded-md w-full {statusBannerClass}" role="status" aria-live="polite">
			{message || 'Ожидание…'}
		</div>

		{#if authUrl && (status === 'pending' || status === 'scanned')}
			{#if isMobileBrowser}
				<a
					href={mobileVKAppUrl(authUrl)}
					target={isIOSBrowser ? undefined : '_blank'}
					rel={isIOSBrowser ? undefined : 'noopener noreferrer'}
					class="kl-btn kl-btn-primary kl-btn-sm no-underline"
				>
					Открыть в приложении VK
				</a>
			{:else}
				<p class="text-[12px] m-0 text-muted">
					Отсканируйте код камерой смартфона или сканером внутри приложения VK.
				</p>
			{/if}
		{/if}
	</div>

	{#snippet footer()}
		<button type="button" class="kl-btn" onclick={() => void startSession()} disabled={status === 'loading'}>
			Новый QR
		</button>
		<button type="button" class="kl-btn" onclick={() => (open = false)}>Закрыть</button>
	{/snippet}
</Modal>
