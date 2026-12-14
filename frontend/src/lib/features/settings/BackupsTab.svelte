<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type SnapshotMeta } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import MoreMenu from '$lib/components/ui/MoreMenu.svelte';
	import { ui } from '$lib/ui.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatBytes } from '$lib/utils/format';
	import BackupExportModal from './BackupExportModal.svelte';
	import BackupRestoreModal from './BackupRestoreModal.svelte';

	/**
	 * Вкладка «Бэкапы»: общее предупреждение о безопасности,
	 * слева — ручное сохранение/восстановление, справа — автоматические снимки перед обновлениями.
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
	const includeBinariesEnabled = $derived(app.settings?.autoSnapshotIncludeBinaries === true);

	async function toggleAutoSnapshot(enabled: boolean) {
		savingToggle = true;
		try {
			const res = await api.patchSettings({ autoSnapshotOnUpdate: enabled });
			app.settings = res.settings;
			app.notify(
				enabled
					? 'Автосохранение снимка перед обновлением включено'
					: 'Автосохранение снимка перед обновлением отключено'
			);
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Не удалось сохранить настройку'));
		} finally {
			savingToggle = false;
		}
	}

	async function toggleIncludeBinaries(enabled: boolean) {
		savingToggle = true;
		try {
			const res = await api.patchSettings({ autoSnapshotIncludeBinaries: enabled });
			app.settings = res.settings;
			app.notify(
				enabled
					? 'Снимки будут включать программу keenloom и ядра протоколов'
					: 'Снимки будут сохранять только настройки'
			);
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Не удалось сохранить настройку'));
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

	function formatSectionsCount(n: number): string {
		const mod10 = n % 10;
		const mod100 = n % 100;
		if (mod10 === 1 && mod100 !== 11) return `${n} раздел`;
		if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return `${n} раздела`;
		return `${n} разделов`;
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
			snapsErr = getErrorMessage(err, 'Не удалось загрузить список снимков');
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
			title: 'Удалить снимок?',
			message: `Снимок от ${formatDate(snap.createdAt)} (версия ${snap.fromVersion}) будет удалён с роутера.`,
			confirmLabel: 'Удалить',
			danger: true
		});
		if (!ok) return;
		try {
			await api.deleteSnapshot(snap.id);
			app.notify('Снимок удалён');
			await loadSnapshots();
		} catch (err) {
			app.notifyError(getErrorMessage(err, 'Не удалось удалить снимок'));
		}
	}

	onMount(() => {
		void loadSnapshots();
	});
</script>

<div class="flex flex-col gap-4">
	<!-- Общее предупреждение во всю ширину для ручных бэкапов и снимков -->
	<div class="text-[12.5px] px-4 py-2.5 rounded-lg bg-warn-soft text-warn border border-warn/25">
		Файлы бэкапов и снимков не защищены паролем и содержат ключи и токены — храните скачанные файлы в надёжном месте и не передавайте другим людям.
	</div>

	<div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
		<!-- Левый блок: ручная резервная копия (в стиле GeneralTab) -->
		<section class="kl-card p-5 flex flex-col gap-3.5">
			<div class="flex items-start gap-3">
				<span class="kl-card-icon teal">
					<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
						<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
						<polyline points="7 10 12 15 17 10" />
						<line x1="12" y1="15" x2="12" y2="3" />
					</svg>
				</span>
				<div class="min-w-0">
					<h2 class="text-[16px] font-semibold m-0">Резервная копия</h2>
					<p class="text-[13px] m-0 mt-0.5 text-muted">
						Выборочное сохранение и восстановление настроек, подключений, аккаунтов и программы.
					</p>
				</div>
			</div>

			<div class="flex items-center justify-between gap-4 pt-3.5 border-t border-border">
				<div class="min-w-0">
					<div class="text-[14px] font-medium">Создать бэкап</div>
					<div class="text-[13px] text-muted">Скачать выбранные разделы в файл</div>
				</div>
				<button
					type="button"
					class="kl-btn kl-btn-sm kl-btn-primary flex-none"
					onclick={() => (exportModalOpen = true)}
				>
					Создать бэкап
				</button>
			</div>

			<div class="flex items-center justify-between gap-4 pt-3.5 border-t border-border">
				<div class="min-w-0">
					<div class="text-[14px] font-medium">Восстановить из файла</div>
					<div class="text-[13px] text-muted">Проверить архив и выбрать нужные разделы</div>
				</div>
				<button type="button" class="kl-btn kl-btn-sm flex-none" onclick={openFileRestore}>
					Восстановить
				</button>
			</div>
		</section>

		<!-- Правый блок: автоматические снимки перед обновлением -->
		<section class="kl-card p-5 flex flex-col gap-3.5">
			<div class="flex items-start justify-between gap-3">
				<div class="flex items-start gap-3 min-w-0 flex-1">
					<span class="kl-card-icon indigo">
						<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
							<path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
							<path d="M3 3v5h5" />
							<path d="M12 7v5l3 2" />
						</svg>
					</span>
					<div class="min-w-0">
						<h2 class="text-[16px] font-semibold m-0">Снимки перед обновлением</h2>
						<p class="text-[13px] m-0 mt-0.5 text-muted">
							Хранятся {retention} последних снимка на случай отката.
						</p>
					</div>
				</div>
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-none"
					disabled={loadingSnaps}
					onclick={() => void loadSnapshots()}
				>
					{loadingSnaps ? 'Обновление…' : 'Обновить'}
				</button>
			</div>

			<div class="flex items-center justify-between gap-4 pt-3.5 border-t border-border">
				<div class="min-w-0">
					<div class="text-[14px] font-medium">Снимок перед обновлением</div>
					<div class="text-[13px] text-muted">Создаётся автоматически при обновлении</div>
				</div>
				<input
					type="checkbox"
					switch
					class="flex-none"
					checked={autoSnapshotEnabled}
					disabled={savingToggle}
					aria-label="Снимок перед обновлением"
					onchange={(e) => void toggleAutoSnapshot(e.currentTarget.checked)}
				/>
			</div>

			<div
				class="flex items-center justify-between gap-4 pt-3.5 border-t border-border {autoSnapshotEnabled
					? ''
					: 'opacity-55'}"
			>
				<div class="min-w-0">
					<div class="text-[14px] font-medium">Включать программу и ядра</div>
					<div class="text-[13px] text-muted">
						Полный откат без интернета (нужно от 40 МБ свободно)
					</div>
				</div>
				<input
					type="checkbox"
					switch
					class="flex-none"
					checked={includeBinariesEnabled}
					disabled={!autoSnapshotEnabled || savingToggle}
					aria-label="Включать программу и ядра"
					onchange={(e) => void toggleIncludeBinaries(e.currentTarget.checked)}
				/>
			</div>

			<div class="pt-3.5 border-t border-border flex flex-col gap-2.5">
				{#if snapsErr}
					<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
						{snapsErr}
					</div>
				{:else if loadingSnaps && snapshots.length === 0}
					<div class="py-4 text-center text-[13px] text-muted">Загрузка списка снимков…</div>
				{:else if snapshots.length === 0}
					<div class="py-3 text-center text-[13px] text-muted">
						{#if autoSnapshotEnabled}
							Снимков пока нет — первый появится перед следующим обновлением.
						{:else}
							Сохранённых снимков нет, автосохранение выключено.
						{/if}
					</div>
				{:else}
					{#each snapshots as snap (snap.id)}
						{@const secList = snap.sections ?? []}
						{@const secNames = secList.map((s) => s.label).join(', ')}
						<div class="p-3 rounded-lg border border-border bg-surface-2 flex flex-col gap-2.5">
							<div class="min-w-0 flex flex-col gap-1">
								<div class="flex items-center justify-between gap-2 flex-wrap">
									<span class="text-[13.5px] font-semibold">
										{formatDate(snap.createdAt)}
									</span>
									<div class="flex items-center gap-1.5 flex-wrap">
										<span class="kl-badge mono">
											{snap.fromVersion || '—'}{snap.targetVersion ? ` → ${snap.targetVersion}` : ''}
										</span>
										{#if snap.targetBranch && snap.targetBranch !== 'main'}
											<span class="kl-badge mono">{snap.targetBranch}</span>
										{/if}
									</div>
								</div>

								<div class="flex items-center gap-2 flex-wrap text-[12px] text-muted" title={secNames}>
									<span class="kl-badge {snap.includesBinaries ? 'kl-badge-ok' : ''}">
										{snap.includesBinaries ? 'С программой' : 'Только настройки'}
									</span>
									<span>{formatSectionsCount(secList.length)}</span>
									<span class="mono text-faint">· {formatBytes(snap.sizeBytes)}</span>
								</div>

								{#if snap.note}
									<div class="text-[12px] text-warn">{snap.note}</div>
								{/if}
							</div>

							<div class="flex items-center justify-end gap-1.5">
								<a
									href={`/api/system/snapshots/${encodeURIComponent(snap.id)}/download`}
									download
									class="kl-btn kl-btn-sm no-underline"
								>
									Скачать
								</a>
								<button
									type="button"
									class="kl-btn kl-btn-sm kl-btn-primary"
									onclick={() => openSnapshotRestore(snap)}
								>
									Восстановить
								</button>
								<MoreMenu
									label="Ещё действия со снимком"
									buttonClass="kl-btn kl-btn-sm kl-btn-icon-only"
								>
									{#snippet children(close)}
										<button
											type="button"
											class="kl-more-menu-item is-danger"
											onclick={() => {
												close();
												void handleDeleteSnapshot(snap);
											}}
										>
											Удалить снимок
										</button>
									{/snippet}
								</MoreMenu>
							</div>
						</div>
					{/each}
				{/if}
			</div>
		</section>
	</div>
</div>

<BackupExportModal bind:open={exportModalOpen} />
<BackupRestoreModal bind:open={restoreModalOpen} snapshot={restoreSnapshot} />
