<script lang="ts">
	import { onMount } from 'svelte';
	import { app } from '$lib/app.svelte';
	import StatusBadge from '$lib/components/ui/StatusBadge.svelte';
	import { formatUptime } from '$lib/utils/format';

	let refreshing = $state(false);

	async function loadOverview() {
		if (refreshing) return;
		refreshing = true;
		try {
			await Promise.all([app.refreshSystemInfo(), app.refreshComponents()]);
		} finally {
			refreshing = false;
		}
	}

	onMount(() => {
		// Избегаем двойного запроса при холодном старте: app.bootstrap() уже загрузил systemInfo и components.
		if (!app.systemInfo || !app.componentsLoaded) {
			void loadOverview();
		}
	});

	const exits = $derived(app.systemInfo?.exits ?? []);
	const activeExits = $derived(exits.filter((e) => e.state === 'up').length);
</script>

<div class="flex flex-col gap-4">
	{#if app.systemInfo && !app.systemInfo.osSupported}
		<div class="kl-card p-4 border border-warn bg-warn-soft">
			<div class="font-semibold text-sm text-warn">
				Обнаружена KeeneticOS {app.systemInfo.router.release} — для OpkgTun требуется KeeneticOS 5.x
			</div>
			<div class="text-[13px] mt-1 text-muted">
				Модули, использующие OpkgTun, требуют KeeneticOS 5.x.
			</div>
		</div>
	{/if}

	<div class="kl-kpi-grid">
		<div class="kl-kpi-card">
			<div class="text-[12px] font-medium text-muted">Роутер / ОС</div>
			<div class="text-lg font-bold mt-0.5 truncate">
				{app.systemInfo?.router?.model || app.systemInfo?.hostname || '—'}
			</div>
			<div class="text-[12px] mono text-faint">
				{app.systemInfo?.router?.release || `${app.systemInfo?.goOS ?? ''} / ${app.systemInfo?.goArch ?? ''}`}
			</div>
		</div>

		<div class="kl-kpi-card">
			<div class="text-[12px] font-medium text-muted">Компоненты / Выходы</div>
			<div class="text-lg font-bold tabular mt-0.5 flex items-baseline gap-2">
				<span>{app.activeComponents.length} <span class="text-[12px] font-medium text-muted">комп.</span></span>
				{#if activeExits > 0}
					<span class="kl-badge kl-badge-ok">{activeExits} онлайн</span>
				{/if}
			</div>
			<div class="text-[12px] text-faint">
				Связь с роутером: {app.systemInfo?.ndmsReady ? app.systemInfo.router.transportMode.toUpperCase() : 'офлайн'} · слотов: {app.systemInfo?.opkgTunMax ?? 0}
			</div>
		</div>

		<div class="kl-kpi-card">
			<div class="text-[12px] font-medium text-muted">Память системы</div>
			<div class="text-lg font-bold mono mt-0.5">
				{#if app.systemInfo && app.systemInfo.memTotalMB > 0}
					{app.systemInfo.memTotalMB - app.systemInfo.memFreeMB} / {app.systemInfo.memTotalMB} МБ
				{:else}
					{app.systemInfo?.appAllocMB ?? 0} МБ (dev)
				{/if}
			</div>
			<div class="text-[12px] mono text-faint">
				keenloom: {app.systemInfo?.appAllocMB ?? 0} МБ · правила сети: {app.systemInfo?.hooksInstalled ? 'OK' : 'нет'}
			</div>
		</div>

		<div class="kl-kpi-card">
			<div class="text-[12px] font-medium text-muted">Время работы / Версия</div>
			<div class="text-lg font-bold mono mt-0.5">
				{app.systemInfo ? formatUptime(app.systemInfo.uptimeSec) : '—'}
			</div>
			<div class="text-[12px] mono text-faint">
				{app.systemInfo?.version ?? '—'} · :{app.systemInfo?.listenPort ?? 7780}
			</div>
		</div>
	</div>

	{#if app.componentsLoaded && app.activeComponents.length === 0}
		<div class="kl-card p-6 flex flex-col items-start gap-3">
			<span class="kl-badge kl-badge-blue">Конструктор keenloom</span>
			<h2 class="text-[17px] font-semibold m-0">Компоненты ещё не установлены</h2>
			<p class="text-[13px] m-0 max-w-[64ch] text-muted">
				keenloom работает по модульному принципу: устанавливайте только те инструменты, которые вам нужны. Неустановленные компоненты не отображаются в меню и не занимают ресурсы роутера.
			</p>
			<a href="/settings?tab=components" class="kl-btn kl-btn-primary no-underline mt-1">
				Открыть каталог компонентов
			</a>
		</div>
	{:else}
		{#if app.activeComponents.length > 0}
			<div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
				{#each app.activeComponents as comp (comp.id)}
					<div class="kl-card p-4 flex flex-col justify-between gap-3">
						<div class="flex items-start justify-between gap-2">
							<div>
								<div class="flex items-center gap-2 flex-wrap">
									<h2 class="text-[15px] font-semibold m-0">{comp.name}</h2>
									{#if comp.badge}
										<span class="kl-badge kl-badge-blue">{comp.badge}</span>
									{/if}
								</div>
								<p class="text-[12px] m-0 mt-1 text-muted">{comp.description}</p>
							</div>
						</div>
						<div class="flex items-center justify-between gap-2 pt-2.5 border-t border-border">
							<div class="text-[12px] text-muted">
								Активно: <strong class="text-text">{comp.summary?.activeCount ?? 0}</strong> / {comp.summary?.totalCount ?? 0}
							</div>
							{#if comp.nav}
								<a href={comp.nav.href} class="kl-btn kl-btn-sm no-underline">Открыть →</a>
							{/if}
						</div>
					</div>
				{/each}
			</div>
		{/if}

		<div class="kl-card overflow-hidden">
			<div class="px-4 py-3.5 border-b border-border flex items-center justify-between flex-wrap gap-2">
				<div>
					<h2 class="text-[16px] font-semibold m-0">Активные сетевые выходы</h2>
					<p class="text-[13px] m-0 mt-0.5 text-muted">
						Общий реестр активных клиентских интерфейсов, доступных в политиках KeeneticOS и другим модулям.
					</p>
				</div>
				<div class="flex items-center gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => void loadOverview()} disabled={refreshing}>
						{refreshing ? 'Обновление…' : 'Обновить'}
					</button>
					<a href="/settings?tab=components" class="kl-btn kl-btn-sm no-underline">Компоненты</a>
				</div>
			</div>

			{#if exits.length > 0}
				<div class="kl-table-wrap">
					<table class="kl-table">
						<thead>
							<tr>
								<th>Имя</th>
								<th>Движок</th>
								<th>Интерфейс</th>
								<th>Статус</th>
								<th>Адрес / MTU</th>
							</tr>
						</thead>
						<tbody>
							{#each exits as ex (ex.instanceId)}
								<tr>
									<td><strong>{ex.name}</strong></td>
									<td>
										<span class="kl-badge kl-badge-blue uppercase">{ex.engine}</span>
									</td>
									<td class="mono">{ex.ndmsIface || ex.kernelIface || '—'}</td>
									<td>
										<StatusBadge text={ex.state} variant={ex.state === 'up' ? 'ok' : 'warn'} />
									</td>
									<td class="mono text-xs text-muted">
										{ex.localAddr || '—'}{ex.mtu ? ` · MTU ${ex.mtu}` : ''}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{:else}
				<div class="p-5 text-[13px] text-muted">
					Активных клиентских выходов пока нет. Запустите туннель в одном из установленных компонентов.
				</div>
			{/if}
		</div>
	{/if}
</div>
