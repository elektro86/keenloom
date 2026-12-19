<script lang="ts">
	import FormField from '$lib/components/patterns/FormField.svelte';
	import FormSection from '$lib/components/patterns/FormSection.svelte';
	import { untrack } from 'svelte';
	import { api, type HubNodeProfile, type HubNodeView } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { PROFILE_TIP } from './asc';

	/**
	 * Единая модалка добавления и редактирования узла на Хабе.
	 */
	let {
		open = $bindable(false),
		node = null,
		allowSpokeToSpoke = false,
		onCreated,
		onSaved
	}: {
		open: boolean;
		/** `null` = добавление нового узла, объект `HubNodeView` = редактирование. */
		node: HubNodeView | null;
		allowSpokeToSpoke: boolean;
		onCreated: (res: { node: HubNodeView; invite: string }) => Promise<void> | void;
		onSaved: () => Promise<void> | void;
	} = $props();

	const isEdit = $derived(node !== null);

	let name = $state('');
	let profile = $state<HubNodeProfile>('bidirectional');
	let allowS2S = $state(false);
	let virtualSubnet = $state('');
	let saving = $state(false);

	let wasOpen = false;
	$effect(() => {
		const isOpen = open;
		if (isOpen && !wasOpen) {
			untrack(() => {
				saving = false;
				if (node) {
					name = node.name;
					profile =
						node.profile === 'admin_only' || node.profile === 'hub_to_spoke' || node.profile === 'bidirectional'
							? node.profile
							: 'admin_only';
					allowS2S = node.allowSpokeToSpoke;
					virtualSubnet = node.virtualSubnet || '';
				} else {
					name = '';
					profile = 'bidirectional';
					allowS2S = allowSpokeToSpoke;
					virtualSubnet = '';
				}
			});
		}
		wasOpen = isOpen;
	});

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (saving) return;
		saving = true;
		try {
			if (node) {
				await api.hubUpdateNode(node.id, {
					name: name.trim(),
					profile,
					allowSpokeToSpoke: allowS2S,
					virtualSubnet: virtualSubnet.trim()
				});
				open = false;
				app.notifySuccess('Настройки узла сохранены');
				await onSaved();
			} else {
				const res = await api.hubAddNode({
					name: name.trim(),
					profile,
					allowSpokeToSpoke: allowS2S
				});
				open = false;
				app.notifySuccess(`Узел «${res.node.name}» добавлен`);
				await onCreated(res);
			}
		} catch (err) {
			app.notifyError(getErrorMessage(err));
		} finally {
			saving = false;
		}
	}
</script>

<Modal bind:open title={isEdit ? 'Настройки узла' : 'Добавить узел'} width="540px">
	<form class="kl-dialog-form" onsubmit={handleSubmit}>
		<div class="kl-dialog-body">
			<FormSection title={isEdit ? 'Общее и доступ' : 'Параметры узла'}>
				<label class="flex flex-col gap-1.5 kl-label">
					Имя узла
					<input class="kl-input" type="text" placeholder="Роутер-2" bind:value={name} required />
				</label>
				<FormField for="hubNodeProf" label="Доступ узла" hint={PROFILE_TIP}>
					<select id="hubNodeProf" class="kl-select" bind:value={profile}>
						<option value="admin_only">Только управление</option>
						<option value="hub_to_spoke">Только к узлу</option>
						<option value="bidirectional">Обмен сетями</option>
					</select>
				</FormField>
				{#if isEdit}
					<FormField for="hubNodeVS" label="Разведение адресов (необязательно)" hint="Запасная сеть при совпадении домашних адресов (например 192.168.1.0/24): устройства узла будут открываться по адресам 10.100.2.X.">
						<input id="hubNodeVS" class="kl-input mono" type="text" placeholder="10.100.2.0/24" bind:value={virtualSubnet} />
					</FormField>
				{/if}
				{#if allowSpokeToSpoke && profile === 'bidirectional'}
					<label class="flex items-center justify-between gap-3 pt-2 border-t border-border cursor-pointer">
						<div>
							<div class="text-[14px] font-medium">Видеть другие узлы</div>
							<div class="text-[12px] text-muted">Разрешить обмен сетями с другими узлами хаба</div>
						</div>
						<input type="checkbox" switch bind:checked={allowS2S} aria-label="Видеть другие узлы" />
					</label>
				{/if}
			</FormSection>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => (open = false)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={saving}>
				{isEdit ? 'Сохранить' : 'Создать и получить ссылку'}
			</button>
		</div>
	</form>
</Modal>
