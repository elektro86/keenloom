<script lang="ts">
	import FormField from '$lib/components/patterns/FormField.svelte';
	import { untrack } from 'svelte';
	import { api, type InstanceView, type ServerUser } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { archDefaultWorkers, WORKER_PRESETS } from './helpers';

	/**
	 * Единая модалка добавления и редактирования пользователя сервера VK TURN.
	 */
	let {
		open = $bindable(false),
		server = null,
		user = null,
		onSaved
	}: {
		open: boolean;
		server: InstanceView | null;
		/** `null` = добавление нового пользователя, объект `ServerUser` = редактирование. */
		user: ServerUser | null;
		onSaved: () => Promise<void> | void;
	} = $props();

	const isEdit = $derived(user !== null);

	let name = $state('');
	let maxWorkers = $state(27);
	let saving = $state(false);

	let wasOpen = false;
	$effect(() => {
		const isOpen = open;
		if (isOpen && !wasOpen) {
			untrack(() => {
				if (!server) return;
				saving = false;
				if (user) {
					name = user.name;
					maxWorkers = Number(user.maxWorkers || archDefaultWorkers());
				} else {
					name = `Клиент #${(server.users?.length ?? 0) + 1}`;
					maxWorkers = archDefaultWorkers();
				}
			});
		}
		wasOpen = isOpen;
	});

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (!server || saving) return;
		saving = true;
		try {
			const cleanName = name.trim() || 'Клиент';
			if (user) {
				await api.updateServerUser(server.id, user.id, {
					name: cleanName,
					maxWorkers: Number(maxWorkers)
				});
				app.notify(`Пользователь «${cleanName}» обновлён`, 'success');
			} else {
				await api.addServerUser(server.id, {
					name: cleanName,
					maxWorkers: Number(maxWorkers)
				});
				app.notify(`Пользователь «${cleanName}» добавлен`, 'success');
			}
			open = false;
			await onSaved();
		} catch (err) {
			app.notifyError(getErrorMessage(err, isEdit ? 'Ошибка обновления пользователя' : 'Ошибка добавления пользователя'));
		} finally {
			saving = false;
		}
	}
</script>

<Modal
	bind:open
	title={isEdit ? `Редактировать пользователя: ${server?.name ?? ''}` : `Новый пользователь: ${server?.name ?? ''}`}
	width="440px"
>
	<form onsubmit={handleSubmit} class="kl-dialog-form">
		<div class="kl-dialog-body">
			<FormField for="srvUserName" label="Имя пользователя / устройства">
				<input id="srvUserName" class="kl-input" type="text" bind:value={name} required />
			</FormField>
			<div class="flex flex-col gap-1.5">
				<label for="srvUserWorkers" class="kl-label">Лимит потоков клиента (кратно 9)</label>
				<div class="flex gap-1.5 items-center flex-wrap">
					<input id="srvUserWorkers" class="kl-input mono w-20" type="number" min="9" max="72" step="9" bind:value={maxWorkers} />
					{#each WORKER_PRESETS as n (n)}
						<button
							type="button"
							class="kl-btn kl-btn-sm mono"
							class:is-chip-active={maxWorkers === n}
							onclick={() => (maxWorkers = n)}
						>
							{n}
						</button>
					{/each}
				</div>
				<span class="kl-hint">
					{server?.engine === 'mrtt'
						? 'Для MRTT это жёсткий лимит сервера при выдаче TURN (клиент не сможет превысить).'
						: 'Для qWDTT это значение по умолчанию, зашиваемое в ссылку подключения.'}
				</span>
			</div>
		</div>

		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => (open = false)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={saving}>
				{#if saving}
					{isEdit ? 'Сохранение…' : 'Добавление…'}
				{:else}
					{isEdit ? 'Сохранить' : 'Добавить'}
				{/if}
			</button>
		</div>
	</form>
</Modal>

<style>
	.is-chip-active {
		background: var(--accent-soft);
		color: var(--accent);
		border-color: var(--accent);
	}
</style>
