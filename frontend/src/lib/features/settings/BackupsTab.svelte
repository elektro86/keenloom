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
	const includeBinariesEnabled = $derived(app.settings?.autoSnapshotIncludeBinaries !== false);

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
					: 'Снимки будут сохранять только настройки (без файлов программы)'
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
	<div class="text-[13px] px-4 py-3 rounded-lg bg-warn-soft text-warn border border-warn/25">
		Файлы резервных копий и снимков перед обновлением не защищены паролем и могут содержать ваши пароли, ключи подключений и токены VK / MAX. Храните скачанные файлы в надёжном месте и не передавайте их другим людям.
	</div>

	<div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
		<!-- Левый блок: ручные резервные копии -->
		<section class="kl-card overflow-hidden">
			<div class="px-5 py-4 border-b border-border">
				<h2 class="text-[16px] font-semibold m-0">Резервная копия</h2>
				<p class="text-[13px] m-0 mt-0.5 text-muted">
					Сохраните настройки и программу в один файл на компьютер или восстановите их обратно с выбором нужных разделов.
				</p>
			</div>

			<div class="p-5 flex flex-col gap-4">
				<div class="text-[12.5px] text-muted flex flex-col gap-1.5">
					<div>В резервную копию можно выборочно включить:</div>
					<ul class="m-0 pl-4 flex flex-col gap-1">
						<li>основные настройки панели и список включённых компонентов;</li>
						<li>подключения, серверы и аккаунты VK / MAX;</li>
						<li>настройки Хаба, узлов и сертификаты безопасности;</li>
						<li>ядра протоколов (MRTT / qWDTT) и саму программу <span class="mono">keenloom</span>.</li>
					</ul>
				</div>

				<div class="pt-3.5 border-t border-border flex items-center gap-2 flex-wrap">
					<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => (exportModalOpen = true)}>
						Создать бэкап…
					</button>
					<button type="button" class="kl-btn kl-btn-sm" onclick={openFileRestore}>
						Восстановить из файла…
					</button>
				</div>
			</div>
		</section>

		<!-- Правый блок: автоматические снимки перед обновлением -->
		<section class="kl-card overflow-hidden">
			<div class="px-5 py-4 border-b border-border flex items-start justify-between gap-3 flex-wrap">
				<div class="min-w-0">
					<h2 class="text-[16px] font-semibold m-0">Снимки перед обновлением</h2>
					<p class="text-[13px] m-0 mt-0.5 text-muted">
						Страховка на случай, если забыли сделать бэкап вручную (хранятся {retention} последних снимка).
					</p>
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

			<!-- Настройки автосохранения -->
			<div class="px-5 py-3.5 border-b border-border bg-surface-2/50 flex flex-col gap-3">
				<label class="flex items-center justify-between gap-4 cursor-pointer select-none">
					<div class="min-w-0">
						<div class="text-[13.5px] font-medium">Сохранять снимок перед каждым обновлением</div>
						<div class="text-[12px] text-muted">
							Срабатывает автоматически при обновлении из веб-панели и через консоль роутера.
						</div>
					</div>
					<input
						type="checkbox"
						switch
						class="flex-none"
						checked={autoSnapshotEnabled}
						disabled={savingToggle}
						onchange={(e) => void toggleAutoSnapshot(e.currentTarget.checked)}
					/>
				</label>

				<label
					class="flex items-center justify-between gap-4 pt-3 border-t border-border select-none {autoSnapshotEnabled
						? 'cursor-pointer'
						: 'opacity-55 cursor-not-allowed'}"
				>
					<div class="min-w-0">
						<div class="text-[13.5px] font-medium">Сохранять версию keenloom и ядра протоколов</div>
						<div class="text-[12px] text-muted">
							Позволит откатить не только настройки, но и саму программу вместе с компонентами без интернета (нужно от 40 МБ свободно).
						</div>
					</div>
					<input
						type="checkbox"
						switch
						class="flex-none"
						checked={includeBinariesEnabled}
						disabled={!autoSnapshotEnabled || savingToggle}
						onchange={(e) => void toggleIncludeBinaries(e.currentTarget.checked)}
					/>
				</label>
			</div>

			<div class="p-5 flex flex-col gap-3">
				{#if snapsErr}
					<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
						{snapsErr}
					</div>
				{:else if loadingSnaps && snapshots.length === 0}
					<div class="py-6 text-center text-[13px] text-muted">Загрузка списка снимков…</div>
				{:else if snapshots.length === 0}
					<div class="py-6 text-center text-[13px] text-muted">
						{#if autoSnapshotEnabled}
							Снимков пока нет — первый появится автоматически перед следующим обновлением <span class="mono">keenloom</span>.
						{:else}
							Сохранённых снимков нет, а автосохранение сейчас выключено.
						{/if}
					</div>
				{:else}
					<div class="flex flex-col gap-2.5">
						{#each snapshots as snap (snap.id)}
							<div class="p-3.5 rounded-lg border border-border bg-surface-2 flex flex-col gap-2.5">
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
											{snap.includesBinaries ? 'Полный откат (с программой)' : 'Только настройки'}
										</span>
									</div>
									<div class="text-[12px] text-muted flex items-center gap-2 flex-wrap">
										<span>Внутри: {(snap.sections ?? []).map((s) => s.label).join(', ') || '—'}</span>
										<span class="mono text-faint">· {formatBytes(snap.sizeBytes)}</span>
									</div>
									{#if snap.note}
										<div class="text-[12px] text-warn">{snap.note}</div>
									{/if}
								</div>

								<div class="flex items-center gap-1.5 flex-wrap">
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
</div>

<BackupExportModal bind:open={exportModalOpen} />
<BackupRestoreModal bind:open={restoreModalOpen} snapshot={restoreSnapshot} />
