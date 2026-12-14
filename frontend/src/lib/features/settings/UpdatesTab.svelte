<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api, type BranchInfo, type UpdateInfo } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatSizeMB } from '$lib/utils/format';
	import ChangelogModal from './ChangelogModal.svelte';

	/**
	 * Вкладка «Обновления»: выбор ветки GitHub/OPKG, проверка, установка с отслеживанием перезапуска
	 * и просмотр списка изменений (`CHANGELOG.md`).
	 */
	let {
		onOpenBackups
	}: {
		onOpenBackups?: () => void;
	} = $props();

	let selectedBranch = $state(app.settings?.updateBranch || 'main');
	let branches = $state<BranchInfo[]>([]);
	let loadingBranches = $state(false);
	let branchesErr = $state('');

	let checkingUpd = $state(false);
	let applyingUpd = $state(false);
	let updProgress = $state(0);
	let updStage = $state('');
	let updInfo = $state<UpdateInfo | null>(null);
	let updErr = $state('');

	let changelogOpen = $state(false);
	let destroyed = false;
	let reloadTimer: ReturnType<typeof setTimeout> | null = null;

	const effectiveBranch = $derived(selectedBranch || 'main');
	const selectedBranchMeta = $derived(branches.find((b) => b.name === effectiveBranch) ?? null);

	$effect(() => {
		if (!updInfo && app.updateInfo && app.updateInfo.branch === effectiveBranch) {
			updInfo = app.updateInfo;
		}
	});

	async function loadBranches() {
		loadingBranches = true;
		branchesErr = '';
		try {
			const res = await api.listUpdateBranches();
			branches = res.branches ?? [];
			if (!selectedBranch) {
				selectedBranch = res.activeBranch || 'main';
			}
		} catch (err) {
			branchesErr = getErrorMessage(err, 'Не удалось получить список веток с GitHub');
		} finally {
			loadingBranches = false;
		}
	}

	async function checkUpdate() {
		checkingUpd = true;
		updErr = '';
		try {
			updInfo = await api.checkSelfUpdate(effectiveBranch, false);
			if (updInfo.branch === (app.settings?.updateBranch || 'main')) {
				app.updateInfo = updInfo;
			}
			if (updInfo.updateAvailable) {
				app.notify(`Ветка ${updInfo.branch}: доступна сборка ${updInfo.latestVersion}`);
			} else {
				app.notify(`Ветка ${updInfo.branch}: установлена актуальная сборка (${updInfo.latestVersion})`);
			}
		} catch (err) {
			updInfo = null;
			updErr = getErrorMessage(err, 'Ошибка проверки обновлений');
			app.notifyError(updErr);
		} finally {
			checkingUpd = false;
		}
	}

	async function applyUpdate(force = false) {
		const targetVer = updInfo?.latestVersion ?? '';
		const prevVer = updInfo?.currentVersion ?? app.systemInfo?.version ?? '';
		const branchToInstall = effectiveBranch;
		applyingUpd = true;
		updErr = '';
		updProgress = 15;
		updStage = `Скачивание .ipk из ветки ${branchToInstall} и проверка SHA-256…`;
		try {
			const res = await api.applySelfUpdate({
				branch: branchToInstall,
				force,
				saveBranch: true
			});
			if (destroyed) return;
			if (!res.updated) {
				updProgress = 0;
				updStage = '';
				applyingUpd = false;
				app.notify(res.message);
				return;
			}
			updProgress = 45;
			updStage = 'Установка через opkg и перезапуск keenloom…';

			let sawOffline = false;
			for (let i = 0; i < 40; i++) {
				await new Promise((r) => setTimeout(r, 1500));
				if (destroyed) return;
				updProgress = Math.min(92, 45 + Math.round((i / 40) * 45));
				try {
					const r = await fetch('/api/system/info', { credentials: 'same-origin', cache: 'no-store' });
					if (destroyed) return;
					if (r.ok) {
						const info = (await r.json()) as { version?: string };
						const ver = info.version ?? '';
						if (
							(targetVer && ver === targetVer && sawOffline) ||
							(targetVer && ver === targetVer && ver !== prevVer) ||
							(sawOffline && i >= 3)
						) {
							updProgress = 100;
							updStage = `Установлено (${ver || targetVer})! Перезагрузка интерфейса…`;
							reloadTimer = setTimeout(() => location.reload(), 600);
							return;
						}
					} else if (r.status === 401 && sawOffline) {
						updProgress = 100;
						updStage = 'Панель перезапустилась! Перезагрузка интерфейса…';
						reloadTimer = setTimeout(() => location.reload(), 600);
						return;
					}
				} catch {
					sawOffline = true;
					updStage = 'Перезапуск сервиса keenloom на роутере…';
				}
			}
			updStage = 'Таймаут ожидания — обновите страницу вручную.';
			applyingUpd = false;
		} catch (err) {
			if (destroyed) return;
			updProgress = 0;
			updStage = '';
			applyingUpd = false;
			updErr = getErrorMessage(err, 'Ошибка обновления');
			app.notifyError(updErr);
		}
	}

	onMount(() => {
		void loadBranches();
	});

	onDestroy(() => {
		destroyed = true;
		if (reloadTimer) {
			clearTimeout(reloadTimer);
			reloadTimer = null;
		}
	});
</script>

<section class="kl-card p-5 flex flex-col gap-4">
	<div class="flex items-start justify-between gap-3 flex-wrap">
		<div class="flex items-start gap-3 min-w-0">
			<span class="kl-card-icon ok">
				<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
					<path d="M6 3v12" />
					<circle cx="18" cy="6" r="3" />
					<circle cx="6" cy="18" r="3" />
					<path d="M18 9a9 9 0 0 1-9 9" />
				</svg>
			</span>
			<div class="min-w-0">
				<h2 class="text-[16px] font-semibold m-0">Обновление keenloom</h2>
				<p class="text-[13px] m-0 mt-0.5 text-muted">
					Выберите <span class="mono">main</span> для стабильного релиза или ветку (<span class="mono">dev</span> и др.) для тестирования.
				</p>
			</div>
		</div>

		<button type="button" class="kl-btn kl-btn-sm flex-none" disabled={loadingBranches} onclick={() => void loadBranches()}>
			{loadingBranches ? 'Загрузка…' : 'Обновить список веток'}
		</button>
	</div>

	<div class="pt-3.5 border-t border-border flex flex-col gap-2">
		<div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2 sm:gap-4">
			<label for="selBranch" class="min-w-0">
				<div class="text-[14px] font-medium">Ветка обновлений</div>
				{#if branchesErr}
					<div class="text-[12px] text-warn">{branchesErr}</div>
				{:else if selectedBranchMeta}
					<div class="flex items-center gap-2 flex-wrap text-[12px] mt-0.5">
						<span
							class="kl-status-dot"
							class:up={selectedBranchMeta.hasBuild}
							class:warn={!selectedBranchMeta.hasBuild}
						></span>
						<span class="text-muted">
							{selectedBranchMeta.hasBuild ? 'Сборка готова' : 'Сборка ещё не опубликована'}
						</span>
						{#if selectedBranchMeta.commit}
							<span class="mono text-faint">· {selectedBranchMeta.commit}</span>
						{/if}
						{#if selectedBranchMeta.tag}
							<span class="mono text-faint">· {selectedBranchMeta.tag}</span>
						{/if}
					</div>
				{:else}
					<div class="text-[12px] text-muted">Канал получения обновлений</div>
				{/if}
			</label>

			<select
				id="selBranch"
				name="updateBranch"
				class="kl-select mono flex-none sm:max-w-[340px]"
				bind:value={selectedBranch}
				onchange={() => {
					updInfo = null;
					updErr = '';
				}}
			>
				{#if branches.length === 0}
					<option value="main">main — стабильный релиз (OPKG)</option>
					<option value="dev">dev — тестовая ветка</option>
					{#if selectedBranch && selectedBranch !== 'main' && selectedBranch !== 'dev'}
						<option value={selectedBranch}>{selectedBranch}</option>
					{/if}
				{:else}
					{#each branches as b (b.name)}
						<option value={b.name}>
							{b.name}{b.name === 'main' ? ' — стабильный релиз (OPKG)' : b.hasBuild ? ` — сборка готова (${b.commit || b.tag})` : ' — нет сборки'}
						</option>
					{/each}
				{/if}
			</select>
		</div>
	</div>

	{#if updErr}
		<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
			{updErr}
		</div>
	{/if}

	{#if updInfo}
		<div class="p-3.5 rounded-md border border-border bg-surface-2 text-[13px] flex flex-col gap-1.5">
			<div class="flex items-center justify-between flex-wrap gap-2">
				<div class="flex items-center gap-2 min-w-0">
					<span
						class="kl-status-dot"
						class:up={!updInfo.updateAvailable}
						class:warn={updInfo.updateAvailable}
					></span>
					<span class="font-semibold">
						Ветка: <span class="mono">{updInfo.branch}</span>
					</span>
					<span class="text-[12px] text-faint">
						· {updInfo.source === 'feed' ? 'OPKG Feed' : 'GitHub Branch'}
					</span>
				</div>
				<span class="text-[12px] font-medium {updInfo.updateAvailable ? 'text-warn' : 'text-ok'}">
					{updInfo.updateAvailable ? 'Доступна новая сборка' : 'Совпадает с текущей'}
				</span>
			</div>
			<div class="mono text-[12px] text-muted">
				Текущая: {updInfo.currentVersion}{updInfo.currentCommit ? ` (${updInfo.currentCommit})` : ''}
				<span class="mx-1.5 text-faint">·</span>
				В ветке: <span class="text-text">{updInfo.latestVersion}{updInfo.latestCommit ? ` (${updInfo.latestCommit})` : ''}</span>
				<span class="mx-1.5 text-faint">·</span>
				{updInfo.arch} · {formatSizeMB(updInfo.size)}
			</div>
		</div>
	{/if}

	{#if applyingUpd || updStage}
		<div class="flex flex-col gap-1.5">
			<div class="w-full h-2 rounded-full overflow-hidden bg-input border border-border">
				<div class="h-full transition-all duration-300 bg-accent" style="width: {updProgress}%;"></div>
			</div>
			<div class="text-[13px] flex items-center justify-between text-muted">
				<span>{updStage}</span>
				<span class="mono tabular">{updProgress}%</span>
			</div>
		</div>
	{/if}

	<div class="pt-3.5 border-t border-border flex items-center justify-between gap-2 flex-wrap">
		<div class="text-[12px] text-muted">
			{#if app.settings?.autoSnapshotOnUpdate === false}
				Автосохранение снимка перед обновлением отключено.
			{:else if app.settings?.autoSnapshotIncludeBinaries === false}
				Перед обновлением сохранится снимок настроек (хранятся 2 последних).
			{:else}
				Перед обновлением сохранится полный снимок с версией программы (хранятся 2 последних).
			{/if}
			{#if onOpenBackups}
				<button type="button" class="underline text-accent bg-transparent border-0 p-0 cursor-pointer text-[12px]" onclick={onOpenBackups}>
					Настроить в «Бэкапах»
				</button>
			{/if}
		</div>
		<div class="flex items-center justify-end gap-2 flex-wrap">
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => (changelogOpen = true)}>
				Список изменений
			</button>
			<button type="button" class="kl-btn kl-btn-sm" disabled={checkingUpd || applyingUpd} onclick={() => void checkUpdate()}>
				{checkingUpd ? 'Проверка…' : `Проверить (${effectiveBranch})`}
			</button>
			{#if updInfo}
				<button
					type="button"
					class="kl-btn kl-btn-sm kl-btn-primary"
					disabled={applyingUpd}
					onclick={() => void applyUpdate(!updInfo?.updateAvailable)}
				>
					{#if applyingUpd}
						Установка…
					{:else if updInfo.updateAvailable}
						Установить {updInfo.latestVersion}
					{:else}
						Переустановить ({updInfo.latestVersion})
					{/if}
				</button>
			{/if}
		</div>
	</div>
</section>

<ChangelogModal
	bind:open={changelogOpen}
	branch={effectiveBranch}
	{updInfo}
	{applyingUpd}
	onApplyUpdate={() => void applyUpdate(false)}
/>
