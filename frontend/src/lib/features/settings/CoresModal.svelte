<script lang="ts">
	import { api, type ComponentInfo } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { ui } from '$lib/ui.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import MoreMenu from '$lib/components/ui/MoreMenu.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatSizeMB } from '$lib/utils/format';

	/**
	 * Модалка управления протокольными ядрами компонента (установка, обновление, ручная загрузка `.tar.gz`, удаление).
	 */
	let {
		open = $bindable(false),
		comp = null,
		restartHintEngines = [],
		onMarkRestartHint,
		onClearRestartHint
	}: {
		open: boolean;
		comp: ComponentInfo | null;
		restartHintEngines: string[];
		onMarkRestartHint: (compId: string, engine: string) => void;
		onClearRestartHint: (compId: string, engine?: string) => void;
	} = $props();

	let busyArtifactKey = $state<string | null>(null);

	async function handleInstall(c: ComponentInfo, engine: string, role = '') {
		const key = `${c.id}:${engine}`;
		const prevCore = c.cores?.find((cr) => cr.engine === engine);
		const wasInstalled = Boolean(prevCore?.installed);
		const hadUpdate = Boolean(prevCore?.updateAvailable);
		const needsRestartHint = wasInstalled && (!role || hadUpdate);
		busyArtifactKey = key;
		try {
			await api.installComponentArtifact(c.id, engine, role);
			await app.refreshComponents();
			if (needsRestartHint) {
				onMarkRestartHint(c.id, engine);
				app.notify(
					`Ядро ${engine.toUpperCase()} ${hadUpdate ? 'обновлено' : 'переустановлено'} — перезапустите запущенные туннели и серверы, чтобы применить новую версию`,
					'warn'
				);
			} else {
				app.notifySuccess(`Ядро ${engine.toUpperCase()} установлено`);
			}
		} catch (err) {
			app.notifyError(getErrorMessage(err, `Ошибка установки ядра ${engine}`));
		} finally {
			busyArtifactKey = null;
		}
	}

	async function handleUpload(c: ComponentInfo, engine: string, e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file) return;
		const key = `${c.id}:${engine}`;
		const prevCore = c.cores?.find((cr) => cr.engine === engine);
		const needsRestartHint = Boolean(prevCore?.installed) || (c.summary?.activeCount ?? 0) > 0;
		busyArtifactKey = key;
		try {
			await api.uploadComponentArtifact(c.id, engine, file);
			await app.refreshComponents();
			if (needsRestartHint) {
				onMarkRestartHint(c.id, engine);
				app.notify(
					`Архив ядра ${engine.toUpperCase()} загружен — перезапустите запущенные туннели и серверы, чтобы применить новую версию`,
					'warn'
				);
			} else {
				app.notifySuccess(`Архив ядра ${engine.toUpperCase()} загружен и распакован`);
			}
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Ошибка загрузки архива ядра'));
		} finally {
			busyArtifactKey = null;
			input.value = '';
		}
	}

	async function handleDelete(c: ComponentInfo, engine: string, role = '') {
		const target = role === 'server' ? 'сервер' : role === 'client' ? 'клиент' : 'ядро';
		const ok = await ui.confirm({
			title: `Удалить ${target} ${engine.toUpperCase()}?`,
			message: role
				? 'С накопителя будут удалены только файлы выбранной роли. Настройки сохранятся.'
				: 'С накопителя будут удалены файлы всех установленных ролей этого ядра. Настройки сохранятся.',
			confirmLabel: 'Удалить',
			danger: true
		});
		if (!ok) return;
		const key = `${c.id}:${engine}`;
		busyArtifactKey = key;
		try {
			await api.deleteComponentArtifact(c.id, engine, role);
			const core = c.cores?.find(item => item.engine === engine);
			if (!role || !core?.roles?.some(r => r.role !== role && r.installed)) onClearRestartHint(c.id, engine);
			await app.refreshComponents();
			app.notifySuccess(role ? 'Роль удалена' : `Ядро ${engine.toUpperCase()} удалено`);
		} catch (err) {
			app.notifyError(getErrorMessage(err, `Ошибка удаления ядра ${engine}`));
		} finally {
			busyArtifactKey = null;
		}
	}
</script>

<Modal
	bind:open
	title={comp ? `Ядра «${comp.name}»` : 'Ядра'}
	subtitle="Установка, обновление и ручная загрузка архивов .tar.gz"
	width="560px"
>
	{#if comp}
		<div class="p-5 flex flex-col">
			{#each comp.cores ?? [] as core, idx (core.engine)}
				{@const artKey = `${comp.id}:${core.engine}`}
				{@const artBusy = busyArtifactKey !== null}
				{@const pct = app.coreProgress[core.engine]}
				<div class="flex flex-col gap-2 {idx > 0 ? 'pt-3.5 mt-3.5 border-t border-border' : ''}">
					<div class="flex items-center justify-between gap-3 flex-wrap">
						<div class="min-w-0 flex-1">
							<div class="flex items-center gap-2 min-w-0 flex-wrap">
								<span
									class="kl-status-dot"
									class:up={core.installed && !core.updateAvailable && !core.requiresKeenloomUpdate}
									class:warn={core.updateAvailable || core.requiresKeenloomUpdate}
								></span>
								<strong class="uppercase text-[14px]">{core.engine}</strong>
								{#if core.requiresKeenloomUpdate}
									<span class="kl-badge kl-badge-warn">Нужен Keenloom ≥ {core.minKeenloomVersion}</span>
								{:else if core.installed && core.updateAvailable && core.latestVersion}
									<span class="kl-badge kl-badge-warn mono">→ {core.latestVersion}</span>
								{/if}
							</div>
							<div class="text-[12px] mono mt-0.5 pl-[17px] truncate text-muted">
								{core.installed ? (core.version || 'Установлено') : 'Не установлено'} · {core.arch}
							</div>
						</div>

						<div class="flex items-center gap-1.5 flex-none">
							<button
								type="button"
								class="kl-btn kl-btn-sm {!core.installed || core.updateAvailable ? 'kl-btn-primary' : ''}"
								disabled={artBusy || core.requiresKeenloomUpdate}
								onclick={() => void handleInstall(comp, core.engine)}
							>
								{#if busyArtifactKey === artKey}
									Установка…
								{:else if !core.installed}
									{core.roles ? 'Установить оба' : 'Установить'}
								{:else if core.updateAvailable}
									Обновить
								{:else}
									Переустановить
								{/if}
							</button>
							<MoreMenu label="Действия с ядром {core.engine}">
								{#snippet children(close)}
									{#if core.installed && core.updateAvailable}
										<button
											type="button"
											class="kl-more-menu-item"
											disabled={artBusy || core.requiresKeenloomUpdate}
											onclick={() => {
												close();
												void handleInstall(comp, core.engine);
											}}
										>
											Переустановить
										</button>
									{/if}
									<label class="kl-more-menu-item">
										Загрузить .tar.gz
										<input
											type="file"
											accept=".tar.gz,.tgz"
											class="hidden"
											disabled={artBusy}
											onchange={(e) => {
												close();
												void handleUpload(comp, core.engine, e);
											}}
										/>
									</label>
									{#if core.installed}
										<button
											type="button"
											class="kl-more-menu-item is-danger"
											disabled={artBusy}
											onclick={() => {
												close();
												void handleDelete(comp, core.engine);
											}}
										>
											Удалить ядро
										</button>
									{/if}
								{/snippet}
							</MoreMenu>
						</div>
					</div>

					{#each core.roles ?? [] as r}
						<div class="flex items-center justify-between gap-2 flex-wrap pl-4 text-[13px]">
							<span>{r.role === 'server' ? 'Сервер' : 'Клиент'}
								<span class="text-muted">
									{#if r.installed}· на диске {formatSizeMB(r.installedBytes)}
									{:else if core.installed && core.updateAvailable && core.sizeBytes}· общее обновление ↓ {formatSizeMB(core.sizeBytes)}
									{:else if r.downloadBytes || core.sizeBytes}· ↓ {formatSizeMB(r.downloadBytes || core.sizeBytes || 0)}{/if}
								</span>
							</span>
							{#if r.installed}
								<MoreMenu label="Действия с {r.role === 'server' ? 'сервером' : 'клиентом'} {core.engine}">
									{#snippet children(close)}
										<button
											type="button"
											class="kl-more-menu-item is-danger"
											disabled={artBusy}
											onclick={() => {
												close();
												void handleDelete(comp, core.engine, r.role);
											}}
										>
											{r.role === 'server' ? 'Удалить сервер' : 'Удалить клиент'}
										</button>
									{/snippet}
								</MoreMenu>
							{:else}
								<button
									type="button"
									class="kl-btn kl-btn-sm"
									disabled={artBusy || core.requiresKeenloomUpdate}
									onclick={() => void handleInstall(comp, core.engine, r.role)}
								>
									Установить
								</button>
							{/if}
						</div>
					{/each}
					{#if pct !== undefined}
						<div class="flex flex-col gap-1">
							<div class="w-full h-1.5 rounded-full overflow-hidden bg-input">
								<div class="h-full transition-all duration-200 bg-accent" style="width: {pct}%;"></div>
							</div>
							<div class="text-[11px] mono text-muted">Загрузка: {pct}%</div>
						</div>
					{/if}
				</div>
			{/each}

			{#if comp.cores?.[0]?.freeBytes !== undefined}
				<div class="mt-4 text-muted text-[12px]">Свободно на накопителе · {comp.cores[0].freeBytes ? formatSizeMB(comp.cores[0].freeBytes) : '0 МБ'}. Стрелка ↓ обозначает размер загрузки.</div>
			{/if}
			{#if restartHintEngines.length > 0}
				<div
					class="mt-4 p-3 rounded-md border flex items-center justify-between gap-2 flex-wrap text-[12px] bg-warn-soft text-warn"
					style="border-color: color-mix(in srgb, var(--warn) 38%, transparent);"
				>
					<span>
						<strong>Перезапустите запущенные туннели и серверы:</strong>
						{restartHintEngines.map((e) => e.toUpperCase()).join(', ')}
						{restartHintEngines.length === 1 ? ' обновлено' : ' обновлены'} на диске.
					</span>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => onClearRestartHint(comp.id)}>
						Понятно
					</button>
				</div>
			{/if}
		</div>
	{/if}
</Modal>
