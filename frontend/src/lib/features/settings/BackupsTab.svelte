<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type SnapshotMeta } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { ui } from '$lib/ui.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatBytes } from '$lib/utils/format';
	import BackupExportModal from './BackupExportModal.svelte';
	import BackupRestoreModal from './BackupRestoreModal.svelte';

	/**
	 * Вкладка «Бэкапы»: выборочное создание и восстановление резервных копий,
	 * а также управление автоматическими снапшотами перед обновлениями (хранятся 2 последних).
	 */
	let snapshots = $state<SnapshotMeta[]>([]);
	let retention = $state(2);
	let loadingSnaps = $state(false);
	let savingToggle = $state(false);
	let snapsErr = $state('');

	let exportModalOpen = $state(false);
	let restoreModalOpen = $state(false);
	let restoreSnapshot = $state<SnapshotMeta | null>(null);

	const autoSnapshotEnabled = $derived(app.settings?.autoSnapshotOnUpdate !== false);

	async function toggleAutoSnapshot(enabled: boolean) {
		savingToggle = true;
		try {
			const res = await api.patchSettings({ autoSnapshotOnUpdate: enabled });
			app.settings = res.settings;
			app.notify(
				enabled
					? 'Автоматические снапшоты перед обновлением включены'
					: 'Автоматические снапшоты перед обновлением отключены'
			);
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Не удалось сохранить настройку снапшотов'));
		} finally {
			savingToggle = false;
		}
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

	async function loadSnapshots() {
		loadingSnaps = true;
		snapsErr = '';
		try {
			const res = await api.listSnapshots();
			snapshots = res.snapshots ?? [];
			if (res.retention > 0) {
				retention = res.retention;
			}
		} catch (err) {
			snapsErr = getErrorMessage(err, 'Не удалось загрузить список снапшотов');
		} finally {
			loadingSnaps = false;
		}
	}

	function openFileRestore() {
		restoreSnapshot = null;
		restoreModalOpen = true;
	}

	function openSnapshotRestore(snap: SnapshotMeta) {
		restoreSnapshot = snap;
		restoreModalOpen = true;
	}

	async function handleDeleteSnapshot(snap: SnapshotMeta) {
		const ok = await ui.confirm({
			title: 'Удалить снапшот?',
			message: `Снапшот от ${formatDate(snap.createdAt)} (${snap.fromVersion}) будет удалён с роутера.`,
			confirmLabel: 'Удалить',
			danger: true
		});
		if (!ok) return;
		try {
			await api.deleteSnapshot(snap.id);
			app.notify('Снапшот удалён');
			await loadSnapshots();
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Не удалось удалить снапшот'));
		}
	}

	onMount(() => {
		void loadSnapshots();
	});
</script>

<div class="flex flex-col gap-4">
	<!-- Ручные бэкапы -->
	<section class="kl-card p-5 flex flex-col gap-4">
		<div class="flex items-start justify-between gap-3 flex-wrap">
			<div class="min-w-0">
				<h2 class="text-[16px] font-semibold m-0">Резервное копирование и восстановление</h2>
				<p class="text-[13px] m-0 mt-0.5 text-muted">
					Выборочный экспорт настроек, инстансов, аккаунтов VK/MAX и конфигурации Хаба в архив <span class="mono">.tar.gz</span> с проверкой SHA-256 при импорте.
				</p>
			</div>
			<div class="flex items-center gap-2 flex-wrap flex-none">
				<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => (exportModalOpen = true)}>
					Создать бэкап…
				</button>
				<button type="button" class="kl-btn kl-btn-sm" onclick={openFileRestore}>
					Восстановить из файла…
				</button>
			</div>
		</div>

		<div class="text-[12.5px] px-3 py-2 rounded-md bg-warn-soft text-warn">
			Архивы бэкапов не шифруются и могут содержать секреты (ключи WireGuard, токены VK/MAX, ключ <span class="mono">vault.key</span> и пароли пользователей серверов). Не передавайте бэкапы третьим лицам.
		</div>
	</section>

	<!-- Автоматические снапшоты обновлений -->
	<section class="kl-card overflow-hidden">
		<div class="px-5 py-4 border-b border-border flex items-start justify-between gap-3 flex-wrap">
			<div class="min-w-0">
				<h2 class="text-[16px] font-semibold m-0">Автоматические снапшоты обновлений</h2>
				<p class="text-[13px] m-0 mt-0.5 text-muted">
					Перед каждым обновлением <span class="mono">keenloom</span> сохраняется полный снимок (конфигурации, ядра компонентов и бинарник <span class="mono">keenloom</span> при наличии ≥ 40 МБ свободно; хранятся {retention} последних).
				</p>
			</div>
			<div class="flex items-center gap-3 flex-wrap flex-none">
				<label class="flex items-center gap-2 text-[13px] cursor-pointer select-none">
					<span class="text-muted">Авто-снапшоты</span>
					<input
						type="checkbox"
						switch
						checked={autoSnapshotEnabled}
						disabled={savingToggle}
						onchange={(e) => void toggleAutoSnapshot(e.currentTarget.checked)}
					/>
				</label>
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-none"
					disabled={loadingSnaps}
					onclick={() => void loadSnapshots()}
				>
					{loadingSnaps ? 'Обновление…' : 'Обновить'}
				</button>
			</div>
		</div>

		<div class="p-5 flex flex-col gap-3">
			{#if snapsErr}
				<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
					{snapsErr}
				</div>
			{:else if loadingSnaps && snapshots.length === 0}
				<div class="py-6 text-center text-[13px] text-muted">Загрузка списка снапшотов…</div>
			{:else if snapshots.length === 0}
				<div class="py-6 text-center text-[13px] text-muted">
					Автоматических снапшотов пока нет — первый создастся автоматически при следующем обновлении <span class="mono">keenloom</span>.
				</div>
			{:else}
				<div class="flex flex-col gap-2.5">
					{#each snapshots as snap (snap.id)}
						<div class="p-3.5 rounded-lg border border-border bg-surface-2 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
							<div class="min-w-0 flex flex-col gap-1">
								<div class="flex items-center gap-2 flex-wrap">
									<span class="text-[14px] font-semibold">
										{formatDate(snap.createdAt)}
									</span>
									<span class="kl-badge mono">
										{snap.fromVersion || '—'}{snap.targetVersion ? ` → ${snap.targetVersion}` : ''}
									</span>
									{#if snap.targetBranch && snap.targetBranch !== 'main'}
										<span class="kl-badge mono">{snap.targetBranch}</span>
									{/if}
									<span class="kl-badge {snap.includesBinaries ? 'kl-badge-ok' : ''}">
										{snap.includesBinaries ? 'полный (с бинарниками)' : 'только конфиги'}
									</span>
								</div>
								<div class="text-[12px] text-muted flex items-center gap-2 flex-wrap">
									<span>Разделы: {(snap.sections ?? []).map((s) => s.label).join(', ') || '—'}</span>
									<span class="mono text-faint">· {formatBytes(snap.sizeBytes)}</span>
								</div>
								{#if snap.note}
									<div class="text-[12px] text-warn">{snap.note}</div>
								{/if}
							</div>

							<div class="flex items-center gap-1.5 flex-wrap flex-none">
								<button
									type="button"
									class="kl-btn kl-btn-sm kl-btn-primary"
									onclick={() => openSnapshotRestore(snap)}
								>
									Восстановить…
								</button>
								<a
									href={`/api/system/snapshots/${encodeURIComponent(snap.id)}/download`}
									download
									class="kl-btn kl-btn-sm no-underline"
								>
									Скачать
								</a>
								<button
									type="button"
									class="kl-btn kl-btn-sm kl-btn-danger"
									onclick={() => void handleDeleteSnapshot(snap)}
								>
									Удалить
								</button>
							</div>
						</div>
					{/each}
				</div>
			{/if}
		</div>
	</section>
</div>

<BackupExportModal bind:open={exportModalOpen} />
<BackupRestoreModal bind:open={restoreModalOpen} snapshot={restoreSnapshot} />
