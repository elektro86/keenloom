<script lang="ts">
	import FormField from '$lib/components/patterns/FormField.svelte';
	import FormSection from '$lib/components/patterns/FormSection.svelte';
	import { untrack } from 'svelte';
	import { api, type HubNodeProfile, type NodeService, type HubNodeView } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import Modal from '$lib/components/ui/Modal.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import MoreMenu from '$lib/components/ui/MoreMenu.svelte';
	import { ui } from '$lib/ui.svelte';
	import { serviceLink } from './services';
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
	let services = $state<NodeService[]>([]);

	async function removeService(service: NodeService) {
		const ok = await ui.confirm({
			title: 'Удалить ссылку?',
			message: `Ссылка «${service.name || 'Новый сервис'}» исчезнет после сохранения. Сам сервис продолжит работать.`,
			confirmLabel: 'Удалить', danger: true
		});
		if (ok) services = services.filter(item => item !== service);
	}

	let wasOpen = false;
	$effect(() => {
		const isOpen = open;
		if (isOpen && !wasOpen) {
			untrack(() => {
				saving = false;
				services = (node?.services ?? []).map(service => ({ ...service, ip: service.ip ?? '' }));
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
					services,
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
					services,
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
			<details class="rounded-lg border border-border bg-subpanel p-3">
				<summary class="cursor-pointer font-medium">Дополнительные сервисы ({services.length})</summary>
				<p class="text-sm text-muted mt-2">Оставьте IP пустым для сервиса на роутере. Для камеры или другого устройства введите его домашний IP. Если сети совпадают, Хаб сам подставит виртуальный адрес.</p>
				{#each services as service, i (service)}
					<div class="mt-3 border-t border-border pt-3 flex flex-col gap-2">
						<div class="flex items-end gap-2">
							<label class="kl-label flex flex-col gap-1 min-w-0 flex-1">Название
								<input class="kl-input" required placeholder="Камера" bind:value={service.name} />
							</label>
							<label class="kl-label flex flex-col gap-1 w-24">Порт
								<input class="kl-input" type="number" min="1" max="65535" required bind:value={service.port} />
							</label>
							<MoreMenu label="Действия со ссылкой {service.name || i + 1}">
								{#snippet children(close)}
									<button type="button" class="kl-more-menu-item is-danger" role="menuitem" onclick={() => { close(); void removeService(service); }}>Удалить ссылку</button>
								{/snippet}
							</MoreMenu>
						</div>
						<label class="kl-label flex flex-col gap-1">IP устройства (необязательно)
							<input class="kl-input" placeholder="Сам узел" inputmode="decimal" bind:value={service.ip} />
						</label>
						{#if node}
							{@const link = serviceLink({ ...node, profile, virtualSubnet: virtualSubnet.trim() }, service)}
							<span class="text-sm text-muted break-all">{link.href ?? link.error}</span>
						{/if}
					</div>
				{/each}
				<button type="button" class="kl-btn kl-btn-sm mt-3" onclick={() => services.push({ name: '', port: 80, ip: '' })}>+ Добавить сервис</button>
			</details>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => (open = false)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={saving}>
				{isEdit ? 'Сохранить' : 'Создать и получить ссылку'}
			</button>
		</div>
	</form>
</Modal>
