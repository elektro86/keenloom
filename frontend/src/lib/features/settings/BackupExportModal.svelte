<script lang="ts">
	import { api, type BackupSectionInfo } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatBytes } from '$lib/utils/format';

	let {
		open = $bindable(false)
	}: {
		open: boolean;
	} = $props();

	let sections = $state<BackupSectionInfo[]>([]);
	let selectedIds = $state<string[]>([]);
	let loading = $state(false);
	let exporting = $state(false);
	let errText = $state('');

	const availableSections = $derived(sections.filter((s) => s.hasData));
	const configSections = $derived(sections.filter((s) => !s.archDependent));
	const programSections = $derived(sections.filter((s) => s.archDependent));
	const allSelected = $derived(
		availableSections.length > 0 && availableSections.every((s) => selectedIds.includes(s.id))
	);
	const selectedSections = $derived(sections.filter((s) => selectedIds.includes(s.id) && s.hasData));
	const selectedTotalBytes = $derived(selectedSections.reduce((acc, s) => acc + s.sizeBytes, 0));
	const missingAccountsHint = $derived.by(() => {
		const hasAccData = sections.some((s) => s.id === 'vkturn.accounts' && s.hasData);
		return (
			hasAccData &&
			selectedIds.includes('vkturn.instances') &&
			!selectedIds.includes('vkturn.accounts')
		);
	});

	$effect(() => {
		if (open) {
			void loadSections();
		}
	});

	async function loadSections() {
		loading = true;
		errText = '';
		try {
			const res = await api.backupSections();
			sections = res.sections ?? [];
			selectedIds = sections.filter((s) => s.hasData).map((s) => s.id);
		} catch (err) {
			errText = getErrorMessage(err, 'Не удалось загрузить список разделов бэкапа');
		} finally {
			loading = false;
		}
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
			selectedIds = availableSections.map((s) => s.id);
		}
	}

	async function handleExport() {
		if (selectedIds.length === 0) return;
		exporting = true;
		errText = '';
		try {
			const { blob, filename } = await api.exportBackup(selectedIds);
			const url = URL.createObjectURL(blob);
			const a = document.createElement('a');
			a.href = url;
			a.download = filename;
			document.body.appendChild(a);
			a.click();
			a.remove();
			setTimeout(() => URL.revokeObjectURL(url), 1000);
			app.notify(`Бэкап сохранён (${filename})`);
			open = false;
		} catch (err) {
			errText = getErrorMessage(err, 'Не удалось создать бэкап');
			app.notifyError(errText);
		} finally {
			exporting = false;
		}
	}
</script>

{#snippet sectionRow(sec: BackupSectionInfo)}
	{@const checked = selectedIds.includes(sec.id) && sec.hasData}
	<label
		class="p-3 flex items-start gap-3 transition-colors select-none {sec.hasData
			? 'cursor-pointer hover:bg-surface-2/60'
			: 'opacity-50 cursor-not-allowed'}"
	>
		<input
			type="checkbox"
			class="mt-0.5 flex-none"
			{checked}
			disabled={!sec.hasData || exporting}
			onchange={() => toggleSection(sec.id)}
		/>
		<div class="min-w-0 flex-1">
			<div class="flex items-baseline justify-between gap-3">
				<span class="text-[13.5px] font-medium">{sec.label}</span>
				<span class="mono text-[12px] text-faint tabular flex-none">
					{sec.hasData ? formatBytes(sec.sizeBytes) : 'пусто'}
				</span>
			</div>
			<div class="text-[12px] text-muted mt-0.5">
				{sec.summary || sec.description}
			</div>
		</div>
	</label>
{/snippet}

<Modal
	bind:open
	title="Создать бэкап"
	subtitle="Отметьте разделы, которые нужно сохранить"
	width="540px"
>
	<div class="p-5 flex flex-col gap-4">
		{#if errText}
			<div class="text-[13px] px-3 py-2 rounded-md bg-err-soft text-err" role="alert">
				{errText}
			</div>
		{/if}

		{#if loading}
			<div class="py-8 text-center text-[13px] text-muted">Сканирование конфигураций…</div>
		{:else if sections.length === 0}
			<div class="py-6 text-center text-[13px] text-muted">Нет доступных данных для резервного копирования.</div>
		{:else}
			<div class="flex items-center justify-between gap-2">
				<span class="text-[12.5px] text-muted">
					Выбрано: <strong class="text-text">{selectedSections.length} из {availableSections.length}</strong>
					{#if selectedTotalBytes > 0}
						<span class="mono text-faint tabular"> · {formatBytes(selectedTotalBytes)}</span>
					{/if}
				</span>
				<button
					type="button"
					class="kl-btn kl-btn-sm"
					disabled={availableSections.length === 0 || exporting}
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
							{@render sectionRow(sec)}
						{/each}
					</div>
				</div>
			{/if}

			{#if programSections.length > 0}
				<div class="flex flex-col gap-1.5">
					<div class="text-[11px] font-semibold uppercase tracking-wider text-faint px-1">
						Файлы программы (только для этого типа роутера)
					</div>
					<div class="rounded-lg border border-border divide-y divide-border overflow-hidden">
						{#each programSections as sec (sec.id)}
							{@render sectionRow(sec)}
						{/each}
					</div>
				</div>
			{/if}

			{#if missingAccountsHint}
				<div class="text-[12px] px-3 py-2 rounded-md border border-border bg-surface-2 text-muted">
					Выбраны подключения VK TURN без раздела «Аккаунты» — при переносе на другой роутер аккаунты VK / MAX придётся добавить заново.
				</div>
			{/if}
		{/if}
	</div>

	{#snippet footer()}
		<button type="button" class="kl-btn kl-btn-sm" disabled={exporting} onclick={() => (open = false)}>
			Отмена
		</button>
		<button
			type="button"
			class="kl-btn kl-btn-sm kl-btn-primary"
			disabled={loading || exporting || selectedSections.length === 0}
			onclick={() => void handleExport()}
		>
			{exporting ? 'Сборка архива…' : 'Скачать бэкап (.tar.gz)'}
		</button>
	{/snippet}
</Modal>
