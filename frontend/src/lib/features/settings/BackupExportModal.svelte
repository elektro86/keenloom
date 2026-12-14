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
	const allSelected = $derived(
		availableSections.length > 0 && availableSections.every((s) => selectedIds.includes(s.id))
	);
	const selectedSections = $derived(sections.filter((s) => selectedIds.includes(s.id) && s.hasData));
	const selectedTotalBytes = $derived(selectedSections.reduce((acc, s) => acc + s.sizeBytes, 0));
	const selectedHasSecrets = $derived(selectedSections.some((s) => s.hasSecrets));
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

	function formatFileCount(n: number): string {
		const mod10 = n % 10;
		const mod100 = n % 100;
		if (mod10 === 1 && mod100 !== 11) return `${n} файл`;
		if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return `${n} файла`;
		return `${n} файлов`;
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

<Modal
	bind:open
	title="Создать бэкап"
	subtitle="Отметьте, что нужно сохранить в файл резервной копии"
	width="580px"
>
	<div class="p-5 flex flex-col gap-3.5">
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
			<div class="flex items-center justify-between gap-2 flex-wrap">
				<span class="text-[12.5px] text-muted">
					Выбрано разделов: <strong class="text-text">{selectedSections.length}</strong> из {availableSections.length}
					{#if selectedTotalBytes > 0}
						<span class="mono text-faint"> · {formatBytes(selectedTotalBytes)}</span>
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

			<div class="flex flex-col gap-2">
				{#each sections as sec (sec.id)}
					{@const checked = selectedIds.includes(sec.id)}
					<label
						class="flex items-start gap-3 p-3 rounded-lg border transition-colors select-none {sec.hasData
							? 'cursor-pointer'
							: 'opacity-55 cursor-not-allowed'} {checked && sec.hasData
							? 'border-accent bg-surface-2'
							: 'border-border bg-surface'}"
					>
						<input
							type="checkbox"
							class="mt-0.5 flex-none"
							checked={checked && sec.hasData}
							disabled={!sec.hasData || exporting}
							onchange={() => toggleSection(sec.id)}
						/>
						<div class="min-w-0 flex-1 flex flex-col gap-1">
							<div class="flex items-center justify-between gap-2 flex-wrap">
								<div class="flex items-center gap-2 flex-wrap min-w-0">
									<span class="text-[13.5px] font-medium">{sec.label}</span>
									{#if sec.hasSecrets}
										<span class="kl-badge kl-badge-warn">пароли и ключи</span>
									{/if}
									{#if sec.archDependent}
										<span class="kl-badge">файлы программы</span>
									{/if}
								</div>
								<span class="mono text-[12px] text-faint flex-none">
									{sec.hasData ? `${formatFileCount(sec.fileCount)} · ${formatBytes(sec.sizeBytes)}` : 'пусто'}
								</span>
							</div>
							<p class="text-[12px] text-muted m-0">{sec.description}</p>
							{#if sec.summary}
								<div class="mono text-[11.5px] text-faint">{sec.summary}</div>
							{/if}
						</div>
					</label>
				{/each}
			</div>

			{#if missingAccountsHint}
				<div class="text-[12.5px] px-3 py-2 rounded-md border border-border bg-surface-2 text-muted">
					Вы выбрали подключения VK TURN без раздела «Аккаунты» — при переносе на другой роутер аккаунты VK/MAX придётся добавить заново.
				</div>
			{/if}

			{#if selectedHasSecrets}
				<div class="text-[12.5px] px-3 py-2 rounded-md bg-warn-soft text-warn">
					Файл бэкапа не защищён паролем и содержит ваши пароли, ключи подключений и токены VK / MAX. Храните его в надёжном месте.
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
