<script lang="ts">
	import { api, type UpdateInfo } from '$lib/api';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { app } from '$lib/app.svelte';
	import {
		displayHeading,
		filterChangelogForUser,
		parseChangelog,
		type ChangelogItem,
		type MdToken
	} from './changelog';

	/**
	 * Модалка просмотра истории изменений (`CHANGELOG.md`) для выбранной ветки.
	 * Использует предтокенизированный вывод `parseChangelog` и `{#snippet}` для рендера inline-токенов.
	 */
	let {
		open = $bindable(false),
		branch = 'main',
		updInfo = null,
		applyingUpd = false,
		onApplyUpdate
	}: {
		open: boolean;
		branch: string;
		updInfo: UpdateInfo | null;
		applyingUpd: boolean;
		onApplyUpdate: () => void;
	} = $props();

	let loading = $state(false);
	let err = $state('');
	let loadedBranch = $state('');
	let markdown = $state('');

	let showAll = $state(false);

	const allSections = $derived(parseChangelog(markdown));
	// Актуальные пользователю версии: при обновлении — от установленной (не включая) до целевой, иначе — только установленная.
	const relevantSections = $derived.by(() => {
		const sameBranch = updInfo !== null && updInfo.branch === branch;
		const current = (sameBranch ? updInfo?.currentVersion : '') || app.systemInfo?.version || '';
		return filterChangelogForUser(
			allSections,
			current,
			sameBranch ? (updInfo?.latestVersion ?? '') : '',
			sameBranch && updInfo?.updateAvailable === true
		);
	});
	const sections = $derived(showAll ? allSections : relevantSections);
	const canToggle = $derived(allSections.length > relevantSections.length);

	$effect(() => {
		if (!open) {
			showAll = false;
			return;
		}
		const targetBranch = branch;
		loadedBranch = targetBranch;
		err = '';
		loading = true;
		void api
			.updateChangelog(targetBranch)
			.then((res) => {
				if (!open) return;
				loadedBranch = res.branch || targetBranch;
				markdown = res.markdown ?? '';
			})
			.catch((e) => {
				if (!open) return;
				err = getErrorMessage(e, 'Не удалось загрузить список изменений');
			})
			.finally(() => {
				loading = false;
			});
	});
</script>

{#snippet renderTokens(tokens: MdToken[])}
	{#each tokens as tok, i (i)}
		{#if tok.kind === 'bold'}
			<strong class="text-text">{@render renderTokens(tok.children ?? [{ kind: 'text', text: tok.text }])}</strong>
		{:else if tok.kind === 'code'}
			<code class="mono px-1 py-0.5 rounded text-[12px] bg-surface-2 text-text">{tok.text}</code>
		{:else if tok.kind === 'link' && tok.href}
			<a href={tok.href} target="_blank" rel="noopener noreferrer" class="underline text-accent">{@render renderTokens(tok.children ?? [{ kind: 'text', text: tok.text }])}</a>
		{:else}
			{tok.text}
		{/if}
	{/each}
{/snippet}

{#snippet renderItems(items: ChangelogItem[])}
	<ul class="m-0 pl-5 flex flex-col gap-1.5 text-muted list-disc marker:text-muted">
		{#each items as item, ii (ii)}
			<li>
				{@render renderTokens(item.tokens)}
				{#if item.sub.length > 0}
					<ul class="mt-1.5 pl-5 flex flex-col gap-1 list-[circle] marker:text-muted">
						{#each item.sub as sub, si (si)}
							<li>{@render renderTokens(sub)}</li>
						{/each}
					</ul>
				{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<Modal bind:open title="Список изменений" width="720px">
	{#snippet headerExtra()}
		{#if loadedBranch}
			<span class="kl-badge mono">{loadedBranch}</span>
		{/if}
	{/snippet}

	<div class="kl-dialog-scroll p-5 flex flex-col gap-5 max-h-[65dvh] overflow-y-auto text-[13.5px] leading-relaxed">
		{#if loading && sections.length === 0}
			<div class="text-muted">Загрузка истории изменений…</div>
		{:else if err}
			<div class="px-3.5 py-2.5 rounded-md bg-err-soft text-err">{err}</div>
		{:else if sections.length === 0}
			<div class="text-muted">История изменений пуста.</div>
		{:else}
			{#each sections as sec, si (`${si}:${sec.heading}`)}
				<section class="flex flex-col gap-2.5 pb-4 border-b border-border last:border-b-0 last:pb-0">
					<h3 class="text-[15px] font-bold m-0 flex items-center gap-2">
						<span>{displayHeading(sec.heading)}</span>
					</h3>
					{#each sec.paragraphs as para, pi (pi)}
						<p class="m-0 text-muted">{@render renderTokens(para)}</p>
					{/each}
					{#if sec.items.length > 0}
						{@render renderItems(sec.items)}
					{/if}
					{#each sec.groups as grp, gi (`${gi}:${grp.title}`)}
						<div class="flex flex-col gap-1.5">
							<div class="text-[13px] font-semibold text-text">{grp.title}</div>
							{#each grp.paragraphs as para, pi (pi)}
								<p class="m-0 text-muted">{@render renderTokens(para)}</p>
							{/each}
							{#if grp.items.length > 0}
							{@render renderItems(grp.items)}
							{/if}
						</div>
					{/each}
				</section>
			{/each}
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex items-center gap-2">
			{#if canToggle || showAll}
				<button type="button" class="kl-btn kl-btn-sm" onclick={() => (showAll = !showAll)}>
					{showAll ? 'Только актуальные' : 'Вся история'}
				</button>
			{/if}
			{#if updInfo?.updateAvailable && updInfo.branch === branch}
				<button
					type="button"
					class="kl-btn kl-btn-primary kl-btn-sm"
					disabled={applyingUpd}
					onclick={() => {
						open = false;
						onApplyUpdate();
					}}
				>
					Обновить keenloom до {updInfo.latestVersion}
				</button>
			{/if}
		</div>
		<button type="button" class="kl-btn kl-btn-sm" onclick={() => (open = false)}>Закрыть</button>
	{/snippet}
</Modal>
