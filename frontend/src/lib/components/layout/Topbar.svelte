<script lang="ts">
	import { page } from '$app/state';
	import { app } from '$lib/app.svelte';
	import { theme } from '$lib/theme.svelte';
	import Icon from '$lib/components/ui/Icon.svelte';

	/**
	 * Верхняя панель приложения: кнопка мобильного drawer, бренд/модель роутера,
	 * индикаторы обновлений и SSE, переключатель темы, настройки и выход.
	 */
	let {
		mobileOpen = $bindable(false),
		headerFull = '',
		headerShort = '',
		loginLabel = ''
	}: {
		mobileOpen: boolean;
		headerFull?: string;
		headerShort?: string;
		loginLabel?: string;
	} = $props();
</script>

<header class="kl-topbar">
	<div class="kl-topbar-left">
		<button
			type="button"
			class="kl-mobile-menu-btn"
			aria-label={mobileOpen ? 'Закрыть меню навигации' : 'Открыть меню навигации'}
			aria-expanded={mobileOpen}
			aria-controls="kl-sidebar"
			onclick={() => (mobileOpen = !mobileOpen)}
		>
			<Icon name="menu" size={18} />
		</button>

		<a href="/" class="kl-brand">
			<span class="kl-brand-word">keenloom</span>
			{#if headerFull}
				<span class="kl-brand-model hidden sm:inline" title={loginLabel}>{headerFull}</span>
				{#if headerShort}
					<span class="kl-brand-model-short sm:hidden" title={loginLabel}>{headerShort}</span>
				{/if}
			{/if}
			{#if app.systemInfo?.version}
				<span class="kl-badge kl-badge-blue kl-brand-ver mono">{app.systemInfo.version}</span>
			{/if}
		</a>
	</div>

	<div class="kl-topbar-right">
		{#if app.updateInfo?.updateAvailable}
			<a
				href="/settings?tab=updates"
				class="kl-badge kl-badge-warn no-underline whitespace-nowrap"
				title="Доступно обновление keenloom {app.updateInfo.latestVersion} (ветка {app.updateInfo.branch}) — нажмите для перехода"
			>
				<span class="w-1.5 h-1.5 rounded-full bg-current"></span>
				<span class="hidden sm:inline">Обновление {app.updateInfo.latestVersion}</span>
				<span class="sm:hidden">Обн.</span>
			</a>
		{/if}

		<span
			class="kl-badge kl-sse-badge"
			class:kl-badge-ok={app.sseConnected}
			class:kl-badge-warn={!app.sseConnected}
			title={app.sseConnected ? 'Живое обновление статуса: онлайн' : 'Живое обновление статуса: переподключение…'}
		>
			<span class="w-1.5 h-1.5 rounded-full bg-current"></span>
			<span class="hidden sm:inline">{app.sseConnected ? 'Онлайн' : 'Переподключение…'}</span>
			<span class="kl-sse-label-short sm:hidden">Сеть</span>
		</span>

		<button
			type="button"
			class="kl-icon-btn"
			title="Переключить тему ({theme.effective === 'dark' ? 'Тёмная' : 'Светлая'})"
			aria-label="Переключить тему"
			onclick={() => theme.toggleQuick()}
		>
			<Icon name={theme.effective === 'dark' ? 'moon' : 'sun'} size={17} />
		</button>

		<a
			href="/settings"
			class="kl-icon-btn"
			class:is-active={page.url.pathname === '/settings'}
			title="Настройки"
			aria-label="Перейти в настройки"
		>
			<Icon name="settings" size={18} />
		</a>

		{#if !app.auth.devMode}
			<button
				type="button"
				class="kl-icon-btn is-danger"
				title="Выйти из сессии ({app.auth.login ?? 'admin'})"
				aria-label="Выйти из сессии"
				onclick={() => void app.logout()}
			>
				<Icon name="logout" size={18} />
			</button>
		{/if}
	</div>
</header>

<style>
	.kl-topbar {
		grid-area: topbar;
		position: sticky;
		top: 0;
		z-index: 40;
		height: var(--topbar-h);
		background: var(--bg-topbar);
		border-bottom: 1px solid var(--border);
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 0 18px;
		gap: 12px;
	}

	.kl-topbar-left,
	.kl-topbar-right {
		display: flex;
		align-items: center;
		gap: 10px;
		min-width: 0;
	}

	.kl-mobile-menu-btn {
		display: none;
		align-items: center;
		justify-content: center;
		width: 34px;
		height: 34px;
		border-radius: 6px;
		border: 1px solid var(--border);
		background: transparent;
		color: var(--text);
		cursor: pointer;
	}
	.kl-mobile-menu-btn:hover {
		background: var(--bg-hover);
	}

	.kl-brand {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		text-decoration: none;
		white-space: nowrap;
		min-width: 0;
	}

	.kl-brand-word {
		flex: none;
		font-size: 18px;
		font-weight: 700;
		letter-spacing: -0.02em;
		line-height: 1;
		color: var(--accent-nav);
	}

	.kl-brand-model,
	.kl-brand-model-short {
		min-width: 0;
		font-size: 13px;
		font-weight: 500;
		line-height: 1;
		color: var(--text-muted);
		overflow: hidden;
		text-overflow: ellipsis;
	}

	@media (max-width: 960px) {
		.kl-mobile-menu-btn {
			display: inline-flex;
			flex: none;
		}
	}

	@media (max-width: 640px) {
		.kl-topbar {
			padding: 0 12px;
			gap: 8px;
		}
		.kl-topbar-left {
			gap: 8px;
		}
		.kl-topbar-right {
			gap: 4px;
			flex: none;
		}
		.kl-brand {
			gap: 6px;
			overflow: hidden;
		}
		.kl-brand-word {
			font-size: 16px;
		}
		.kl-brand-ver {
			display: none;
		}
	}

	@media (max-width: 440px) {
		.kl-sse-label-short {
			display: none;
		}
		.kl-sse-badge {
			padding: 6px 8px;
		}
	}
</style>
