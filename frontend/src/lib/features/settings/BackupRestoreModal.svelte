<script lang="ts">
	import { onDestroy } from 'svelte';
	import {
		api,
		type BackupInspectResult,
		type BackupSectionInfo,
		type SnapshotMeta
	} from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatBytes } from '$lib/utils/format';

	let {
		open = $bindable(false),
		snapshot = null
	}: {
		open: boolean;
		/** Если передан снапшот, модалка сразу переходит к выбору его секций без загрузки файла. */
		snapshot?: SnapshotMeta | null;
	} = $props();

	let fileInputEl = $state<HTMLInputElement | undefined>(undefined);
	let dragOver = $state(false);
	let inspecting = $state(false);
	let inspectRes = $state<BackupInspectResult | null>(null);
	let selectedIds = $state<string[]>([]);
	let restoring = $state(false);
	let restoreProgress = $state(0);
	let restoreStage = $state('');
	let restoreWarnings = $state<string[]>([]);
	let newPortUrl = $state('');
	let errText = $state('');

	let destroyed = false;
	let reloadTimer: ReturnType<typeof setTimeout> | null = null;

	const sections = $derived<BackupSectionInfo[]>(
		snapshot ? (snapshot.sections ?? []) : (inspectRes?.sections ?? [])
	);
	const configSections = $derived(sections.filter((s) => !s.archDependent));
	const programSections = $derived(sections.filter((s) => s.archDependent));
	const compatibleSections = $derived(sections.filter((s) => !s.incompatibleReason));
	const allSelected = $derived(
		compatibleSections.length > 0 && compatibleSections.every((s) => selectedIds.includes(s.id))
	);
	const missingAccountsHint = $derived.by(() => {
		const hasAcc = sections.some((s) => s.id === 'vkturn.accounts');
		return (
			hasAcc &&
			selectedIds.includes('vkturn.instances') &&
			!selectedIds.includes('vkturn.accounts')
		);
	});
	const modalTitle = $derived(
		snapshot ? 'Восстановить из снимка' : 'Восстановить из бэкапа'
	);
	const modalSubtitle = $derived(
		snapshot
			? `Снимок от ${formatDate(snapshot.createdAt)} · выберите, что нужно вернуть`
			: 'Выберите файл бэкапа и отметьте разделы, которые нужно восстановить'
	);

	$effect(() => {
		if (open) {
			resetState();
			if (snapshot) {
				selectedIds = (snapshot.sections ?? [])
					.filter((s) => !s.incompatibleReason)
					.map((s) => s.id);
			}
		}
	});

	function resetState() {
		dragOver = false;
		inspecting = false;
		inspectRes = null;
		selectedIds = [];
		restoring = false;
		restoreProgress = 0;
		restoreStage = '';
		restoreWarnings = [];
		newPortUrl = '';
		errText = '';
	}

	function formatDate(raw?: string): string {
		if (!raw) return '—';
		const d = new Date(raw);
		if (Number.isNaN(d.getTime())) return raw;
		return d.toLocaleString('ru-RU', {
			day: '2-digit',
			month: '2-digit',
			year: 'numeric',
			hour: '2-digit',
			minute: '2-digit'
		});
	}

	function toggleSection(id: string) {
		if (selectedIds.includes(id)) {
			selectedIds = selectedIds.filter((x) => x !== id);
		} else {
			selectedIds = [...selectedIds, id];
		}
	}

	function toggleAll() {
		if (allSelected) {
			selectedIds = [];
		} else {
			selectedIds = compatibleSections.map((s) => s.id);
		}
	}

	async function inspectFile(file: File) {
		inspecting = true;
		errText = '';
		inspectRes = null;
		selectedIds = [];
		try {
			const res = await api.inspectBackup(file);
			inspectRes = res;
			selectedIds = (res.sections ?? [])
				.filter((s) => !s.incompatibleReason)
				.map((s) => s.id);
		} catch (err) {
			errText = getErrorMessage(err, 'Не удалось проверить архив бэкапа');
		} finally {
			inspecting = false;
		}
	}

	function handleFileChange(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (file) {
			void inspectFile(file);
		}
		input.value = '';
	}

	function handleDrop(e: DragEvent) {
		e.preventDefault();
		dragOver = false;
		const file = e.dataTransfer?.files?.[0];
		if (file) {
			void inspectFile(file);
		}
	}

	async function handleRestore() {
		if (selectedIds.length === 0) return;
		if (!snapshot && !inspectRes?.stagingToken) return;

		restoring = true;
		errText = '';
		restoreWarnings = [];
		newPortUrl = '';
		restoreProgress = 20;
		restoreStage = 'Проверка архива и применение выбранных разделов…';

		try {
			const res = await api.restoreBackup(
				snapshot
					? { snapshotId: snapshot.id, sections: selectedIds }
					: { stagingToken: inspectRes!.stagingToken, sections: selectedIds }
			);
			if (destroyed) return;
			restoreWarnings = res.warnings ?? [];

			if (res.newListenPort && res.newListenPort > 0) {
				const proto = window.location.protocol;
				const host = window.location.hostname;
				newPortUrl = `${proto}//${host}:${res.newListenPort}/settings?tab=backups`;
			}

			if (!res.autoRestarted) {
				restoreProgress = 100;
				restoreStage = res.message;
				restoring = false;
				app.notify(res.message);
				return;
			}

			restoreProgress = 50;
			restoreStage = 'Перезапуск службы keenloom на роутере…';

			if (newPortUrl) {
				// Если порт Web UI сменился, даём службе 4 секунды на рестарт и переходим на новый порт.
				await new Promise((r) => setTimeout(r, 4000));
				if (destroyed) return;
				restoreProgress = 100;
				restoreStage = `Порт Web UI изменился — переход на ${newPortUrl}…`;
				reloadTimer = setTimeout(() => {
					window.location.href = newPortUrl;
				}, 800);
				return;
			}

			let sawOffline = false;
			for (let i = 0; i < 35; i++) {
				await new Promise((r) => setTimeout(r, 1500));
				if (destroyed) return;
				restoreProgress = Math.min(94, 50 + Math.round((i / 35) * 44));
				try {
					const r = await fetch('/api/system/info', {
						credentials: 'same-origin',
						cache: 'no-store'
					});
					if (destroyed) return;
					if ((r.ok || r.status === 401) && (sawOffline || i >= 3)) {
						restoreProgress = 100;
						restoreStage = 'Бэкап восстановлен! Перезагрузка интерфейса…';
						reloadTimer = setTimeout(() => window.location.reload(), 600);
						return;
					}
				} catch {
					sawOffline = true;
					restoreStage = 'Ожидание запуска службы keenloom…';
				}
			}

			restoreStage = 'Таймаут ожидания перезапуска — обновите страницу вручную.';
			restoring = false;
		} catch (err) {
			if (destroyed) return;
			restoring = false;
			restoreProgress = 0;
			restoreStage = '';
			errText = getErrorMessage(err, 'Ошибка восстановления из бэкапа');
			app.notifyError(errText);
		}
	}

	onDestroy(() => {
		destroyed = true;
		if (reloadTimer) {
			clearTimeout(reloadTimer);
			reloadTimer = null;
		}
	});
</script>

<Modal bind:open title={modalTitle} subtitle={modalSubtitle} width="600px">
	<div class="p-5 flex flex-col gap-3.5">
		{#if errText}
			<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
				{errText}
			</div>
		{/if}

		<!-- Шаг 1: загрузка файла (только если открыто не из снапшота) -->
		{#if !snapshot && !inspectRes}
			<input
				bind:this={fileInputEl}
				type="file"
				accept=".tar.gz,.tgz,application/gzip"
				class="hidden"
				onchange={handleFileChange}
			/>
			<div
				role="button"
				tabindex="0"
				class="p-6 rounded-lg border-2 border-dashed text-center flex flex-col items-center gap-2 transition-colors cursor-pointer {dragOver
					? 'border-accent bg-surface-2'
					: 'border-border bg-surface-2/60'}"
				onclick={() => !inspecting && fileInputEl?.click()}
				onkeydown={(e) => {
					if ((e.key === 'Enter' || e.key === ' ') && !inspecting) {
						e.preventDefault();
						fileInputEl?.click();
					}
				}}
				ondragover={(e) => {
					e.preventDefault();
					dragOver = true;
				}}
				ondragleave={() => (dragOver = false)}
				ondrop={handleDrop}
			>
				<div class="text-[14px] font-medium">
					{inspecting ? 'Проверка целостности файла…' : 'Выберите или перетащите файл бэкапа (.tar.gz)'}
				</div>
				<div class="text-[12px] text-muted">
					Сначала файл будет проверен без изменения текущих настроек, затем вы сможете выбрать нужные разделы.
				</div>
			</div>
		{:else}
			<!-- Метаданные архива / снапшота -->
			<div class="p-3 rounded-lg border border-border bg-surface-2 text-[12.5px] flex flex-col gap-1">
				{#if snapshot}
					<div class="flex items-center justify-between gap-2 flex-wrap">
						<span class="font-semibold">
							Снимок перед обновлением
							<span class="mono font-normal text-muted">
								{snapshot.fromVersion}{snapshot.targetVersion ? ` → ${snapshot.targetVersion}` : ''}
							</span>
						</span>
						<span class="mono text-faint">{formatBytes(snapshot.sizeBytes)}</span>
					</div>
					<div class="mono text-[11.5px] text-muted">
						Создан: {formatDate(snapshot.createdAt)}
						{#if snapshot.fromBranch}
							· ветка {snapshot.fromBranch}
						{/if}
					</div>
				{:else if inspectRes}
					<div class="flex items-center justify-between gap-2 flex-wrap">
						<span class="font-semibold">
							Бэкап keenloom <span class="mono font-normal">{inspectRes.manifest.app.version || '—'}</span>
						</span>
						<button
							type="button"
							class="kl-btn kl-btn-sm"
							disabled={restoring}
							onclick={() => {
								inspectRes = null;
								selectedIds = [];
								errText = '';
							}}
						>
							Другой файл
						</button>
					</div>
					<div class="mono text-[11.5px] text-muted">
						Создан: {formatDate(inspectRes.manifest.createdAt)}
						{#if inspectRes.manifest.app.routerModel}
							· {inspectRes.manifest.app.routerModel}
						{/if}
						{#if inspectRes.manifest.app.arch}
							· {inspectRes.manifest.app.arch}
						{/if}
					</div>
				{/if}
			</div>

			{#if inspectRes?.warnings && inspectRes.warnings.length > 0}
				<div class="flex flex-col gap-1.5">
					{#each inspectRes.warnings as w, idx (idx)}
						<div class="text-[12.5px] px-3 py-2 rounded-md bg-warn-soft text-warn">
							{w}
						</div>
					{/each}
				</div>
			{/if}

			<!-- Выбор разделов -->
			<div class="flex items-center justify-between gap-2">
				<span class="text-[12.5px] text-muted">
					Выбрано: <strong class="text-text">{selectedIds.length} из {compatibleSections.length}</strong>
				</span>
				<button
					type="button"
					class="kl-btn kl-btn-sm"
					disabled={compatibleSections.length === 0 || restoring}
					onclick={toggleAll}
				>
					{allSelected ? 'Снять всё' : 'Выбрать всё'}
				</button>
			</div>

			{#if configSections.length > 0}
				<div class="flex flex-col gap-1.5">
					<div class="text-[11px] font-semibold uppercase tracking-wider text-faint px-1">
						Настройки и данные
					</div>
					<div class="rounded-lg border border-border divide-y divide-border overflow-hidden">
						{#each configSections as sec (sec.id)}
							{@const disabledSec = Boolean(sec.incompatibleReason)}
							{@const checked = !disabledSec && selectedIds.includes(sec.id)}
							<label
								class="p-3 flex items-start gap-3 transition-colors select-none {disabledSec
									? 'opacity-50 cursor-not-allowed'
									: 'cursor-pointer hover:bg-surface-2/60'}"
							>
								<input
									type="checkbox"
									class="mt-0.5 flex-none"
									{checked}
									disabled={restoring || disabledSec}
									onchange={() => toggleSection(sec.id)}
								/>
								<div class="min-w-0 flex-1">
									<div class="flex items-baseline justify-between gap-3">
										<span class="text-[13.5px] font-medium">{sec.label}</span>
										<span class="mono text-[12px] text-faint tabular flex-none">
											{formatBytes(sec.sizeBytes)}
										</span>
									</div>
									<div class="text-[12px] text-muted mt-0.5">
										{sec.summary || sec.description}
									</div>
									{#if sec.incompatibleReason}
										<div class="text-[12px] text-warn mt-0.5">{sec.incompatibleReason}</div>
									{/if}
								</div>
							</label>
						{/each}
					</div>
				</div>
			{/if}

			{#if programSections.length > 0}
				<div class="flex flex-col gap-1.5">
					<div class="text-[11px] font-semibold uppercase tracking-wider text-faint px-1">
						Файлы программы
					</div>
					<div class="rounded-lg border border-border divide-y divide-border overflow-hidden">
						{#each programSections as sec (sec.id)}
							{@const disabledSec = Boolean(sec.incompatibleReason)}
							{@const checked = !disabledSec && selectedIds.includes(sec.id)}
							<label
								class="p-3 flex items-start gap-3 transition-colors select-none {disabledSec
									? 'opacity-50 cursor-not-allowed'
									: 'cursor-pointer hover:bg-surface-2/60'}"
							>
								<input
									type="checkbox"
									class="mt-0.5 flex-none"
									{checked}
									disabled={restoring || disabledSec}
									onchange={() => toggleSection(sec.id)}
								/>
								<div class="min-w-0 flex-1">
									<div class="flex items-baseline justify-between gap-3">
										<span class="text-[13.5px] font-medium">{sec.label}</span>
										<span class="mono text-[12px] text-faint tabular flex-none">
											{formatBytes(sec.sizeBytes)}
										</span>
									</div>
									<div class="text-[12px] text-muted mt-0.5">
										{sec.summary || sec.description}
									</div>
									{#if sec.incompatibleReason}
										<div class="text-[12px] text-warn mt-0.5">{sec.incompatibleReason}</div>
									{/if}
								</div>
							</label>
						{/each}
					</div>
				</div>
			{/if}

			{#if missingAccountsHint}
				<div class="text-[12.5px] px-3 py-2 rounded-md bg-warn-soft text-warn">
					Вы выбрали подключения VK TURN без раздела «Аккаунты» — убедитесь, что нужные аккаунты VK / MAX уже добавлены на этом роутере.
				</div>
			{/if}

			<div class="text-[12px] text-muted">
				Выбранные разделы заменят текущие настройки на роутере, после чего панель <span class="mono">keenloom</span> автоматически перезапустится (связь прервётся на пару секунд).
			</div>
		{/if}

		{#if restoring || restoreStage}
			<div class="flex flex-col gap-1.5">
				<div class="w-full h-2 rounded-full overflow-hidden bg-input border border-border">
					<div class="h-full transition-all duration-300 bg-accent" style="width: {restoreProgress}%;"></div>
				</div>
				<div class="text-[12.5px] flex items-center justify-between text-muted gap-2">
					<span>{restoreStage}</span>
					<span class="mono tabular">{restoreProgress}%</span>
				</div>
			</div>
		{/if}

		{#if newPortUrl}
			<div class="text-[12.5px] px-3 py-2 rounded-md bg-warn-soft text-warn">
				Порт Web UI изменился. Если страница не открылась автоматически, перейдите по адресу:
				<a href={newPortUrl} class="underline mono">{newPortUrl}</a>
			</div>
		{/if}

		{#if restoreWarnings.length > 0}
			<div class="flex flex-col gap-1">
				{#each restoreWarnings as w, idx (idx)}
					<div class="text-[12px] px-3 py-2 rounded-md border border-border bg-surface-2 text-muted">
						{w}
					</div>
				{/each}
			</div>
		{/if}
	</div>

	{#snippet footer()}
		<button type="button" class="kl-btn kl-btn-sm" disabled={restoring} onclick={() => (open = false)}>
			Закрыть
		</button>
		{#if snapshot || inspectRes}
			<button
				type="button"
				class="kl-btn kl-btn-sm kl-btn-primary"
				disabled={restoring || selectedIds.length === 0}
				onclick={() => void handleRestore()}
			>
				{restoring ? 'Восстановление…' : 'Восстановить выбранное'}
			</button>
		{/if}
	{/snippet}
</Modal>
