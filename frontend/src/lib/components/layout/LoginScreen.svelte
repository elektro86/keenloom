<script lang="ts">
	import { onDestroy } from 'svelte';
	import { APIError } from '$lib/api';
	import { app } from '$lib/app.svelte';

	/**
	 * Экран авторизации администратора роутера.
	 * Показывается только когда `!app.auth.authenticated`; корректно очищает таймер rate-limit при размонтировании.
	 */
	let { routerLabel = '' }: { routerLabel?: string } = $props();

	let loginUser = $state('admin');
	let loginPass = $state('');
	let loginBusy = $state(false);
	let loginErr = $state('');
	let retryCountdown = $state(0);
	let countdownTimer: ReturnType<typeof setInterval> | null = null;

	function stopCountdown() {
		if (countdownTimer) {
			clearInterval(countdownTimer);
			countdownTimer = null;
		}
	}

	async function handleLogin(e: SubmitEvent) {
		e.preventDefault();
		if (loginBusy || retryCountdown > 0) return;
		loginBusy = true;
		loginErr = '';
		try {
			await app.login(loginUser.trim(), loginPass);
			loginPass = '';
		} catch (err) {
			if (err instanceof APIError) {
				loginErr = err.message;
				if (err.retryAfter && err.retryAfter > 0) {
					stopCountdown();
					retryCountdown = err.retryAfter;
					countdownTimer = setInterval(() => {
						retryCountdown = Math.max(0, retryCountdown - 1);
						if (retryCountdown === 0) stopCountdown();
					}, 1000);
				}
			} else {
				loginErr = 'Ошибка подключения к keenloom';
			}
		} finally {
			loginBusy = false;
		}
	}

	onDestroy(stopCountdown);
</script>

<main class="min-h-[100dvh] grid place-items-center p-4">
	<div class="kl-card w-full max-w-[390px] p-6">
		<div class="flex items-center gap-3 mb-5">
			<svg class="w-9 h-9 shrink-0 rounded-lg" viewBox="0 0 64 64" fill="none" aria-hidden="true">
				<defs>
					<linearGradient id="klLoginBg" x1="6" y1="4" x2="58" y2="60" gradientUnits="userSpaceOnUse">
						<stop offset="0%" stop-color="#29b3ff" />
						<stop offset="100%" stop-color="#0077cc" />
					</linearGradient>
				</defs>
				<rect width="64" height="64" rx="15" fill="url(#klLoginBg)" />
				<g stroke="#ffffff" stroke-width="5.6" stroke-linecap="round" stroke-linejoin="round">
					<path d="M16 17V47" />
					<path d="M31 27L16.5 37.5" />
					<path d="M21.5 34.5L32 47" />
					<path d="M40.5 17V41.5Q40.5 47 46 47H48.5" />
				</g>
			</svg>
			<div class="min-w-0">
				<h1 class="text-[18px] font-bold leading-tight m-0 tracking-tight" style="color: var(--accent-nav);">keenloom</h1>
				<p class="text-[13px] m-0 mt-0.5 truncate text-muted">
					{routerLabel || 'Учётная запись администратора Keenetic'}
				</p>
			</div>
		</div>

		<form onsubmit={handleLogin} class="flex flex-col gap-3.5">
			<div class="flex flex-col gap-1">
				<label for="loginUser" class="text-xs font-semibold">Логин роутера</label>
				<input
					id="loginUser"
					class="kl-input"
					type="text"
					autocomplete="username"
					bind:value={loginUser}
					required
				/>
			</div>

			<div class="flex flex-col gap-1">
				<label for="loginPass" class="text-xs font-semibold">Пароль роутера</label>
				<input
					id="loginPass"
					class="kl-input"
					type="password"
					autocomplete="current-password"
					placeholder="Введите пароль"
					bind:value={loginPass}
					required
				/>
			</div>

			{#if loginErr}
				<div class="text-xs px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
					{loginErr}{#if retryCountdown > 0} ({retryCountdown} с){/if}
				</div>
			{/if}

			<button type="submit" class="kl-btn kl-btn-primary w-full mt-1" disabled={loginBusy || retryCountdown > 0}>
				{#if loginBusy}Проверка…{:else if retryCountdown > 0}Подождите {retryCountdown} с{:else}Войти{/if}
			</button>
		</form>
	</div>
</main>
