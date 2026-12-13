<script lang="ts">
	import { onMount } from 'svelte';
	import {
		api,
		APIError,
		type HubDecodedInvite,
		type HubNodeView,
		type HubStatusView,
		type HubSuggestView
	} from '$lib/api';
	import { app } from '$lib/app.svelte';

	let loading = $state(true);
	let busy = $state(false);
	let status = $state<HubStatusView | null>(null);
	let suggest = $state<HubSuggestView | null>(null);

	// Режим выбора на пустом экране: '' | 'create' | 'join'
	let setupMode = $state<'' | 'create' | 'join'>('');

	// Форма создания Хаба
	let hubName = $state('Основной хаб');
	let hubHost = $state('');
	let hubSubnet = $state('10.188.0.1/24');
	let hubEnableWG = $state(true);
	let hubWGPort = $state(51820);
	let hubEnableVKTurn = $state(false);
	let hubVKTurnEngine = $state<'qwdtt' | 'mrtt'>('qwdtt');
	let hubVKTurnPort = $state(56100);
	let hubCtrlPort = $state(9443);
	let hubAutoApprove = $state(true);
	let hubAllowS2S = $state(false);
	let hubSelectedSubnets = $state<string[]>([]);

	// Форма подключения узла (Spoke)
	let inviteInput = $state('');
	let decoded = $state<HubDecodedInvite | null>(null);
	let spokeSelectedSubnets = $state<string[]>([]);
	let spokeAllowAdmin = $state(true);
	let spokeVirtualSubnet = $state('');

	// Форма добавления узла на Хабе
	let showAddNode = $state(false);
	let newNodeName = $state('');
	let newNodeTransport = $state('ndms-wg');
	let newNodeProfile = $state<'admin_only' | 'hub_to_spoke' | 'bidirectional'>('bidirectional');
	let newNodeS2S = $state(false);

	// Модалка приглашения
	let inviteModalText = $state('');
	let inviteModalTitle = $state('');

	// Редактирование узла
	let editNode = $state<HubNodeView | null>(null);
	let editNodeName = $state('');
	let editNodeProfile = $state<'admin_only' | 'hub_to_spoke' | 'bidirectional'>('bidirectional');
	let editNodeS2S = $state(false);
	let editNodeEnabled = $state(true);
	let editNodeVirtualSubnet = $state('');

	// Редактирование Хаба
	let showEditHub = $state(false);

	// Редактирование Узла (Spoke)
	let editSpokeSubnets = $state<string[]>([]);
	let editSpokeAdmin = $state(true);
	let editSpokeVirtual = $state('');

	const profileLabels: Record<string, string> = {
		admin_only: 'Только администрирование',
		hub_to_spoke: 'Хаб → Узел (односторонний)',
		bidirectional: 'Объединение подсетей (Site-to-Site)'
	};

	const transportLabels: Record<string, string> = {
		'ndms-wg': 'WireGuard (KeeneticOS)',
		qwdtt: 'VK TURN (qWDTT)',
		mrtt: 'VK TURN (MRTT)'
	};

	function formatBytes(n?: number): string {
		if (!n || n <= 0) return '0 Б';
		const units = ['Б', 'КБ', 'МБ', 'ГБ'];
		let v = n;
		let i = 0;
		while (v >= 1024 && i < units.length - 1) {
			v /= 1024;
			i++;
		}
		return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
	}

	function toggleSubnet(list: string[], cidr: string): string[] {
		return list.includes(cidr) ? list.filter((c) => c !== cidr) : [...list, cidr];
	}

	function errMsg(err: unknown): string {
		if (err instanceof APIError) return err.message;
		if (err instanceof Error) return err.message;
		return 'Неизвестная ошибка';
	}

	async function loadAll() {
		loading = true;
		try {
			status = await api.hubStatus();
			if (!status.role) {
				suggest = await api.hubSuggest();
				hubHost = suggest.externalHost || '';
				hubSubnet = suggest.hubSubnet || '10.188.0.1/24';
				hubWGPort = suggest.wgPort || 51820;
				hubCtrlPort = suggest.controlPort || 9443;
				const br0 = suggest.localSubnets?.find((s) => s.name === 'Bridge0');
				hubSelectedSubnets = br0 ? [br0.cidr] : [];
			} else if (status.role === 'hub' && status.hub) {
				hubName = status.hub.name;
				hubHost = status.hub.externalHost;
				hubSubnet = status.hub.hubSubnet;
				hubWGPort = status.hub.wgListenPort || 51820;
				hubAutoApprove = status.hub.autoApproveSubnets;
				hubAllowS2S = status.hub.allowSpokeToSpoke;
				hubSelectedSubnets = [...(status.hub.localSubnets ?? [])];
			} else if (status.role === 'spoke' && status.spoke) {
				editSpokeSubnets = [...(status.spoke.localSubnets ?? [])];
				editSpokeAdmin = status.spoke.allowRemoteAdmin;
				editSpokeVirtual = status.spoke.virtualSubnet || '';
			}
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		void loadAll();
	});

	async function handleCreateHub(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			status = await api.hubCreate({
				name: hubName.trim(),
				externalHost: hubHost.trim(),
				hubSubnet: hubSubnet.trim(),
				controlPort: Number(hubCtrlPort),
				localSubnets: hubSelectedSubnets,
				autoApproveSubnets: hubAutoApprove,
				allowSpokeToSpoke: hubAllowS2S,
				enableWg: hubEnableWG,
				wgListenPort: Number(hubWGPort),
				enableVkTurn: hubEnableVKTurn,
				vkTurnEngine: hubVKTurnEngine,
				vkTurnUdpPort: Number(hubVKTurnPort)
			});
			setupMode = '';
			app.notifySuccess('Хаб создан и запущен');
			void app.refreshComponents();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleUpdateHub(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			status = await api.hubUpdate({
				name: hubName.trim(),
				externalHost: hubHost.trim(),
				localSubnets: hubSelectedSubnets,
				hasLocalSubnets: true,
				autoApproveSubnets: hubAutoApprove,
				allowSpokeToSpoke: hubAllowS2S,
				wgListenPort: Number(hubWGPort)
			});
			showEditHub = false;
			app.notifySuccess('Настройки Хаба обновлены');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDeleteHub() {
		if (!confirm('Удалить Хаб, все узлы, интерфейсы и маршруты Хаба на этом роутере?')) return;
		busy = true;
		try {
			await api.hubDelete();
			app.notifySuccess('Хаб удалён');
			await loadAll();
			void app.refreshComponents();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleAddNode(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			const res = await api.hubAddNode({
				name: newNodeName.trim(),
				transport: newNodeTransport,
				profile: newNodeProfile,
				allowSpokeToSpoke: newNodeS2S
			});
			showAddNode = false;
			newNodeName = '';
			inviteModalTitle = `Приглашение для «${res.node.name}»`;
			inviteModalText = res.invite;
			app.notifySuccess(`Узел «${res.node.name}» создан`);
			await loadAll();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function openNodeInvite(node: HubNodeView) {
		busy = true;
		try {
			const res = await api.hubNodeInvite(node.id);
			inviteModalTitle = `Приглашение для «${node.name}»`;
			inviteModalText = res.invite;
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	function startEditNode(node: HubNodeView) {
		editNode = node;
		editNodeName = node.name;
		editNodeProfile = (node.profile as 'admin_only' | 'hub_to_spoke' | 'bidirectional') || 'admin_only';
		editNodeS2S = node.allowSpokeToSpoke;
		editNodeEnabled = node.enabled;
		editNodeVirtualSubnet = node.virtualSubnet || '';
	}

	async function handleSaveNode(e: SubmitEvent) {
		e.preventDefault();
		if (!editNode) return;
		busy = true;
		try {
			await api.hubUpdateNode(editNode.id, {
				name: editNodeName.trim(),
				profile: editNodeProfile,
				allowSpokeToSpoke: editNodeS2S,
				enabled: editNodeEnabled,
				virtualSubnet: editNodeVirtualSubnet.trim()
			});
			editNode = null;
			app.notifySuccess('Настройки узла сохранены');
			await loadAll();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleApproveSubnets(node: HubNodeView, approve: boolean) {
		busy = true;
		try {
			await api.hubApproveNodeSubnets(node.id, approve);
			app.notifySuccess(approve ? 'Подсети одобрены и применены' : 'Запрос подсетей отклонён');
			await loadAll();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDeleteNode(node: HubNodeView) {
		if (!confirm(`Удалить узел «${node.name}» (${node.tunnelIp})?`)) return;
		busy = true;
		try {
			await api.hubDeleteNode(node.id);
			app.notifySuccess('Узел удалён');
			await loadAll();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDecodeInvite() {
		if (!inviteInput.trim()) return;
		busy = true;
		try {
			decoded = await api.hubDecodeInvite(inviteInput.trim());
			spokeSelectedSubnets = [...(decoded.suggestedSubnets ?? [])];
			spokeVirtualSubnet = '';
		} catch (err) {
			decoded = null;
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleConnectSpoke(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			status = await api.hubConnectSpoke({
				invite: inviteInput.trim(),
				localSubnets: spokeSelectedSubnets,
				allowRemoteAdmin: spokeAllowAdmin,
				virtualSubnet: spokeVirtualSubnet.trim() || undefined
			});
			setupMode = '';
			decoded = null;
			inviteInput = '';
			app.notifySuccess('Роутер подключён к Хабу');
			void app.refreshComponents();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleUpdateSpoke(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			status = await api.hubUpdateSpoke({
				localSubnets: editSpokeSubnets,
				hasLocalSubnets: true,
				allowRemoteAdmin: editSpokeAdmin,
				virtualSubnet: editSpokeVirtual.trim()
			});
			app.notifySuccess('Настройки узла обновлены');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleSpokeCheckin() {
		busy = true;
		try {
			status = await api.hubTriggerCheckin();
			app.notifySuccess('Синхронизация с Хабом выполнена');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDisconnectSpoke() {
		if (!confirm('Отключиться от Хаба и удалить созданный интерфейс и маршруты?')) return;
		busy = true;
		try {
			await api.hubDisconnectSpoke();
			app.notifySuccess('Роутер отключён от Хаба');
			await loadAll();
			void app.refreshComponents();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function copyText(text: string) {
		try {
			await navigator.clipboard.writeText(text);
			app.notifySuccess('Скопировано в буфер обмена');
		} catch {
			app.notifyError('Не удалось скопировать');
		}
	}
</script>

<div class="flex flex-col gap-5 max-w-5xl">
	{#if loading}
		<div class="kl-card p-6 text-sm" style="color: var(--text-muted);">Загрузка состояния Хаба…</div>
	{:else if !status || !status.role}
		<!-- Экран выбора роли -->
		{#if !setupMode}
			<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
				<div class="kl-card p-6 flex flex-col justify-between gap-4">
					<div>
						<div class="flex items-center justify-between gap-2 mb-2">
							<h2 class="text-base font-bold m-0">Создать хаб</h2>
							<span class="kl-badge kl-badge-accent">Главный роутер</span>
						</div>
						<p class="text-sm m-0" style="color: var(--text-muted);">
							Разверните Хаб на основном роутере (дома или в офисе), чтобы объединить локальные подсети
							филиалов и получить удалённый доступ к настройке всех своих Keenetic из одного окна.
						</p>
					</div>
					<button
						type="button"
						class="kl-btn kl-btn-primary w-full"
						onclick={() => (setupMode = 'create')}
					>
						Создать хаб на этом роутере
					</button>
				</div>

				<div class="kl-card p-6 flex flex-col justify-between gap-4">
					<div>
						<div class="flex items-center justify-between gap-2 mb-2">
							<h2 class="text-base font-bold m-0">Подключиться к хабу</h2>
							<span class="kl-badge">Удалённый узел</span>
						</div>
						<p class="text-sm m-0" style="color: var(--text-muted);">
							Подключите этот роутер (дача, родители, филиал) к существующему Хабу по одной
							ссылке-приглашению <code>klhub://</code> — маршруты и права настроятся автоматически.
						</p>
					</div>
					<button
						type="button"
						class="kl-btn w-full"
						onclick={() => (setupMode = 'join')}
					>
						Подключиться по приглашению
					</button>
				</div>
			</div>
		{:else if setupMode === 'create'}
			<form class="kl-card p-6 flex flex-col gap-4" onsubmit={handleCreateHub}>
				<div class="flex items-center justify-between gap-2">
					<h2 class="text-base font-bold m-0">Создание Хаба</h2>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => (setupMode = '')}>Назад</button>
				</div>

				{#if status && !status.hasWireGuard}
					<div class="text-xs px-3 py-2.5 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
						В прошивке KeeneticOS не обнаружен системный компонент <strong>«WireGuard VPN»</strong>.
						Установите его в веб-интерфейсе Keenetic («Параметры системы → Изменить набор компонентов»),
						чтобы использовать прямой транспорт без лишней нагрузки на роутер.
					</div>
				{/if}

				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Название Хаба
						<input class="kl-input" type="text" bind:value={hubName} required />
					</label>
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Внешний адрес (KeenDNS или белый IP)
						<input class="kl-input" type="text" placeholder="myhome.keenetic.pro" bind:value={hubHost} required />
					</label>
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Служебная подсеть Хаба
						<input class="kl-input font-mono" type="text" bind:value={hubSubnet} required />
					</label>
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Порт Control API (внутри туннеля)
						<input class="kl-input font-mono" type="number" min="1024" max="65535" bind:value={hubCtrlPort} required />
					</label>
				</div>

				<div class="flex flex-col gap-2.5 pt-1 border-t" style="border-color: var(--border);">
					<span class="text-xs font-semibold">Транспорты Хаба (можно включить оба одновременно)</span>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="p-3 rounded-md border flex flex-col gap-2" style="border-color: var(--border);">
							<label class="flex items-center gap-2 text-xs font-semibold cursor-pointer">
								<input type="checkbox" bind:checked={hubEnableWG} />
								<span>WireGuard (нативный KeeneticOS)</span>
							</label>
							<p class="text-[11px] m-0" style="color: var(--text-muted);">Для обычных роутеров без белых списков. Работает в ядре без лишних бинарников.</p>
							{#if hubEnableWG}
								<label class="flex flex-col gap-1 text-[11px] font-semibold">
									UDP-порт
									<input class="kl-input font-mono" type="number" min="1024" max="65535" bind:value={hubWGPort} required />
								</label>
							{/if}
						</div>
						<div class="p-3 rounded-md border flex flex-col gap-2" style="border-color: var(--border);">
							<label class="flex items-center gap-2 text-xs font-semibold cursor-pointer">
								<input type="checkbox" bind:checked={hubEnableVKTurn} />
								<span>VK TURN (qWDTT / MRTT)</span>
							</label>
							<p class="text-[11px] m-0" style="color: var(--text-muted);">Для модемов, DPI и белых списков. Переиспользует установленные ядра и VK Teams.</p>
							{#if hubEnableVKTurn}
								<div class="grid grid-cols-2 gap-2">
									<label class="flex flex-col gap-1 text-[11px] font-semibold">
										Ядро
										<select class="kl-input" bind:value={hubVKTurnEngine}>
											<option value="qwdtt">qWDTT</option>
											<option value="mrtt">MRTT</option>
										</select>
									</label>
									<label class="flex flex-col gap-1 text-[11px] font-semibold">
										UDP-порт
										<input class="kl-input font-mono" type="number" min="1024" max="65535" bind:value={hubVKTurnPort} required />
									</label>
								</div>
							{/if}
						</div>
					</div>
				</div>

				<div class="flex flex-col gap-2">
					<span class="text-xs font-semibold">Локальные подсети Хаба (открыть для узлов Site-to-Site)</span>
					<div class="flex flex-wrap gap-2">
						{#each suggest?.localSubnets ?? status?.localSubnets ?? [] as sub (sub.cidr)}
							<label class="flex items-center gap-2 text-xs px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									checked={hubSelectedSubnets.includes(sub.cidr)}
									onchange={() => (hubSelectedSubnets = toggleSubnet(hubSelectedSubnets, sub.cidr))}
								/>
								<span>{sub.name}{#if sub.description} ({sub.description}){/if}</span>
								<code class="text-[11px]">{sub.cidr}</code>
							</label>
						{/each}
					</div>
				</div>

				<div class="flex flex-col gap-2 pt-1">
					<label class="flex items-center gap-2 text-xs cursor-pointer">
						<input type="checkbox" bind:checked={hubAutoApprove} />
						<span>Автоматически принимать подсети от подключённых узлов (без ручного подтверждения)</span>
					</label>
					<label class="flex items-center gap-2 text-xs cursor-pointer">
						<input type="checkbox" bind:checked={hubAllowS2S} />
						<span>Разрешить маршрутизацию между филиалами (Spoke-to-Spoke)</span>
					</label>
				</div>

				<div class="flex justify-end gap-2 pt-2">
					<button type="button" class="kl-btn" onclick={() => (setupMode = '')}>Отмена</button>
					<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
						{busy ? 'Создание…' : 'Создать хаб'}
					</button>
				</div>
			</form>
		{:else if setupMode === 'join'}
			<div class="kl-card p-6 flex flex-col gap-4">
				<div class="flex items-center justify-between gap-2">
					<h2 class="text-base font-bold m-0">Подключение к Хабу</h2>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => { setupMode = ''; decoded = null; }}>Назад</button>
				</div>

				<div class="flex flex-col gap-2">
					<label for="inviteBox" class="text-xs font-semibold">Ссылка-приглашение (<code>klhub://…</code>)</label>
					<div class="flex flex-col sm:flex-row gap-2">
						<input
							id="inviteBox"
							class="kl-input font-mono flex-1"
							type="text"
							placeholder="klhub://eyJ2IjoxLC..."
							bind:value={inviteInput}
						/>
						<button type="button" class="kl-btn" disabled={busy || !inviteInput.trim()} onclick={handleDecodeInvite}>
							Проверить
						</button>
					</div>
				</div>

				{#if decoded}
					<form class="flex flex-col gap-4 pt-2 border-t" style="border-color: var(--border);" onsubmit={handleConnectSpoke}>
						<div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs">
							<div><span style="color: var(--text-muted);">Хаб:</span> <strong>{decoded.invite.hubName}</strong> ({decoded.invite.host}:{decoded.invite.port})</div>
							<div><span style="color: var(--text-muted);">Транспорт:</span> <strong>{transportLabels[decoded.invite.transport] ?? decoded.invite.transport}</strong></div>
							<div><span style="color: var(--text-muted);">Выданный IP узла:</span> <code>{decoded.invite.nodeTunIp}</code></div>
							<div><span style="color: var(--text-muted);">Профиль доступа:</span> <strong>{profileLabels[decoded.invite.profile] ?? decoded.invite.profile}</strong></div>
						</div>

						{#if decoded.conflictingCidrs && decoded.conflictingCidrs.length > 0}
							<div class="text-xs px-3 py-2.5 rounded-md flex flex-col gap-2" style="background: var(--warn-soft); color: var(--warn);">
								<div>
									<strong>Обнаружено совпадение подсетей:</strong> <code>{decoded.conflictingCidrs.join(', ')}</code> совпадает с подсетью Хаба.
									Для прямого доступа смените LAN-подсеть на одном из роутеров (например на <code>192.168.9.1/24</code>),
									оставьте только администрирование по <code>{decoded.invite.nodeTunIp}</code>, либо задайте виртуальную подсеть 1:1.
								</div>
								{#if decoded.suggestedVirtualSubnet}
									<div class="flex flex-wrap items-center gap-2">
										<input
											class="kl-input font-mono text-xs w-44"
											type="text"
											placeholder={decoded.suggestedVirtualSubnet}
											bind:value={spokeVirtualSubnet}
										/>
										<button
											type="button"
											class="kl-btn kl-btn-sm"
											onclick={() => (spokeVirtualSubnet = decoded?.suggestedVirtualSubnet || '')}
										>
											Подставить {decoded.suggestedVirtualSubnet}
										</button>
									</div>
								{/if}
							</div>
						{/if}

						<div class="flex flex-col gap-2">
							<span class="text-xs font-semibold">Какие локальные подсети этого роутера открыть Хабу</span>
							<div class="flex flex-wrap gap-2">
								{#each decoded.localSubnets ?? [] as sub (sub.cidr)}
									{@const isConflict = decoded.conflictingCidrs?.includes(sub.cidr) ?? false}
									<label class="flex items-center gap-2 text-xs px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
										<input
											type="checkbox"
											disabled={isConflict}
											checked={spokeSelectedSubnets.includes(sub.cidr)}
											onchange={() => (spokeSelectedSubnets = toggleSubnet(spokeSelectedSubnets, sub.cidr))}
										/>
										<span>{sub.name}</span>
										<code class="text-[11px]">{sub.cidr}</code>
										{#if isConflict}<span class="kl-badge kl-badge-warn">Конфликт</span>{/if}
									</label>
								{/each}
							</div>
						</div>

						<label class="flex items-center gap-2 text-xs cursor-pointer">
							<input type="checkbox" bind:checked={spokeAllowAdmin} />
							<span>Разрешить удалённое администрирование этого роутера (Keenetic и KeenLoom) из Хаба</span>
						</label>

						<div class="flex justify-end gap-2">
							<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
								{busy ? 'Подключение…' : 'Подключиться к Хабу'}
							</button>
						</div>
					</form>
				{/if}
			</div>
		{/if}
	{:else if status.role === 'hub' && status.hub}
		{@const hub = status.hub}
		<!-- Карточка Хаба -->
		<div class="kl-card p-5 flex flex-col gap-4">
			<div class="flex flex-wrap items-start justify-between gap-3">
				<div>
					<div class="flex items-center gap-2 flex-wrap">
						<h2 class="text-base font-bold m-0">{hub.name}</h2>
						<span class="kl-badge kl-badge-ok">Хаб активен</span>
						{#if hub.wgEnabled}
							<span class="kl-badge font-mono">{hub.wgIface || 'WireGuard'} :{hub.wgListenPort}</span>
						{/if}
						{#if hub.vkTurnEnabled}
							<span class="kl-badge font-mono">VK TURN ({(hub.vkTurnEngine || 'qwdtt').toUpperCase()}) :{hub.vkTurnUdpPort}</span>
						{/if}
					</div>
					<p class="text-xs m-0 mt-1" style="color: var(--text-muted);">
						Адрес: <code>{hub.externalHost}</code> · Подсеть Хаба: <code>{hub.hubSubnet}</code> · Открытые сегменты:
						{#if hub.localSubnets && hub.localSubnets.length > 0}
							<code>{hub.localSubnets.join(', ')}</code>
						{:else}
							<span>нет (только администрирование)</span>
						{/if}
					</p>
				</div>
				<div class="flex flex-wrap gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => void loadAll()} disabled={busy}>Обновить</button>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => (showEditHub = !showEditHub)}>Настройки</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={handleDeleteHub} disabled={busy}>Удалить хаб</button>
				</div>
			</div>

			{#if showEditHub}
				<form class="flex flex-col gap-3 pt-3 border-t" style="border-color: var(--border);" onsubmit={handleUpdateHub}>
					<div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
						<label class="flex flex-col gap-1 text-xs font-semibold">
							Название
							<input class="kl-input" type="text" bind:value={hubName} required />
						</label>
						<label class="flex flex-col gap-1 text-xs font-semibold">
							Внешний адрес
							<input class="kl-input" type="text" bind:value={hubHost} required />
						</label>
						<label class="flex flex-col gap-1 text-xs font-semibold">
							Порт WireGuard
							<input class="kl-input font-mono" type="number" min="1024" max="65535" bind:value={hubWGPort} required />
						</label>
					</div>
					<div class="flex flex-wrap gap-2">
						{#each status.localSubnets ?? [] as sub (sub.cidr)}
							<label class="flex items-center gap-2 text-xs px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									checked={hubSelectedSubnets.includes(sub.cidr)}
									onchange={() => (hubSelectedSubnets = toggleSubnet(hubSelectedSubnets, sub.cidr))}
								/>
								<span>{sub.name}</span>
								<code class="text-[11px]">{sub.cidr}</code>
							</label>
						{/each}
					</div>
					<div class="flex flex-wrap gap-4">
						<label class="flex items-center gap-2 text-xs cursor-pointer">
							<input type="checkbox" bind:checked={hubAutoApprove} />
							<span>Автоодобрение подсетей узлов</span>
						</label>
						<label class="flex items-center gap-2 text-xs cursor-pointer">
							<input type="checkbox" bind:checked={hubAllowS2S} />
							<span>Spoke-to-Spoke между филиалами</span>
						</label>
					</div>
					<div class="flex justify-end gap-2">
						<button type="button" class="kl-btn kl-btn-sm" onclick={() => (showEditHub = false)}>Отмена</button>
						<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Сохранить</button>
					</div>
				</form>
			{/if}
		</div>

		<!-- Список узлов -->
		<div class="flex items-center justify-between gap-2">
			<h3 class="text-sm font-bold m-0">Подключённые узлы ({hub.nodes.length})</h3>
			<button
				type="button"
				class="kl-btn kl-btn-primary kl-btn-sm"
				onclick={() => {
					newNodeTransport = hub.wgEnabled ? 'ndms-wg' : (hub.vkTurnEngine || 'qwdtt');
					showAddNode = !showAddNode;
				}}
			>
				+ Добавить узел
			</button>
		</div>

		{#if showAddNode}
			<form class="kl-card p-5 flex flex-col gap-3.5" onsubmit={handleAddNode}>
				<h4 class="text-sm font-bold m-0">Новый удалённый роутер (узел)</h4>
				<div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Имя узла
						<input class="kl-input" type="text" placeholder="Дача / Родители" bind:value={newNodeName} required />
					</label>
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Транспорт
						<select class="kl-input" bind:value={newNodeTransport}>
							{#if hub.wgEnabled}
								<option value="ndms-wg">WireGuard (KeeneticOS)</option>
							{/if}
							{#if hub.vkTurnEnabled}
								<option value={hub.vkTurnEngine || 'qwdtt'}>VK TURN ({(hub.vkTurnEngine || 'qwdtt').toUpperCase()})</option>
							{/if}
						</select>
					</label>
					<label class="flex flex-col gap-1 text-xs font-semibold">
						Видимость подсетей
						<select class="kl-input" bind:value={newNodeProfile}>
							<option value="admin_only">Только администрирование</option>
							<option value="hub_to_spoke">Хаб → Узел (односторонний)</option>
							<option value="bidirectional">Объединение подсетей (Site-to-Site)</option>
						</select>
					</label>
				</div>
				{#if hub.allowSpokeToSpoke && newNodeProfile === 'bidirectional'}
					<label class="flex items-center gap-2 text-xs cursor-pointer">
						<input type="checkbox" bind:checked={newNodeS2S} />
						<span>Разрешить этому узлу видеть подсети других филиалов (Spoke-to-Spoke)</span>
					</label>
				{/if}
				<div class="flex justify-end gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => (showAddNode = false)}>Отмена</button>
					<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Создать и получить приглашение</button>
				</div>
			</form>
		{/if}

		{#if hub.nodes.length === 0}
			<div class="kl-card p-6 text-center text-sm" style="color: var(--text-muted);">
				Узлов пока нет. Нажмите <strong>«+ Добавить узел»</strong>, чтобы сгенерировать ссылку-приглашение для удалённого роутера.
			</div>
		{:else}
			<div class="flex flex-col gap-3">
				{#each hub.nodes as node (node.id)}
					<div class="kl-card p-4 flex flex-col gap-3">
						<div class="flex flex-wrap items-start justify-between gap-3">
							<div class="flex flex-col gap-1">
								<div class="flex items-center gap-2 flex-wrap">
									<span class="w-2 h-2 rounded-full" style="background: {node.online ? 'var(--ok)' : 'var(--text-muted)'};"></span>
									<strong class="text-sm">{node.name}</strong>
									<code class="text-xs">{node.tunnelIp}</code>
									<span class="kl-badge">{transportLabels[node.transport] ?? node.transport}</span>
									<span class="kl-badge">{profileLabels[node.profile] ?? node.profile}</span>
									{#if !node.enabled}<span class="kl-badge kl-badge-warn">Выключен</span>{/if}
								</div>
								<div class="text-xs flex flex-wrap gap-x-3 gap-y-1" style="color: var(--text-muted);">
									{#if node.meta?.model}
										<span>{node.meta.model} (OS {node.meta.osVersion || '?'})</span>
									{/if}
									{#if node.meta?.keenloomVer}
										<span>keenloom {node.meta.keenloomVer}</span>
									{/if}
									{#if (node.rxBytes ?? 0) > 0 || (node.txBytes ?? 0) > 0}
										<span>↓ {formatBytes(node.rxBytes)} / ↑ {formatBytes(node.txBytes)}</span>
									{/if}
									{#if node.approvedSubnets && node.approvedSubnets.length > 0}
										<span>Подсети: <code>{node.approvedSubnets.join(', ')}</code></span>
									{/if}
									{#if node.virtualSubnet}
										<span>Виртуальная 1:1: <code>{node.virtualSubnet}</code></span>
									{/if}
								</div>
							</div>

							<div class="flex flex-wrap gap-1.5">
								{#if node.meta?.remoteAdmin !== false}
									<a
										class="kl-btn kl-btn-sm"
										href="http://{node.tunnelIp}:{node.meta?.keenloomPort || 9000}"
										target="_blank"
										rel="noopener noreferrer"
										title="Прямой доступ к KeenLoom из LAN Хаба"
									>
										KeenLoom ↗
									</a>
									<a
										class="kl-btn kl-btn-sm"
										href="/api/modules/hub/nodes/{encodeURIComponent(node.id)}/proxy/keenloom/"
										target="_blank"
										rel="noopener noreferrer"
										title="Открыть KeenLoom через встроенный прокси Хаба (работает и при удалённом входе)"
									>
										Прокси ↗
									</a>
									<a
										class="kl-btn kl-btn-sm"
										href="http://{node.tunnelIp}:{node.meta?.ndmsHttpPort || 80}"
										target="_blank"
										rel="noopener noreferrer"
										title="Открыть веб-интерфейс Keenetic"
									>
										Keenetic ↗
									</a>
								{/if}
								<button type="button" class="kl-btn kl-btn-sm" onclick={() => openNodeInvite(node)}>Приглашение</button>
								<button type="button" class="kl-btn kl-btn-sm" onclick={() => startEditNode(node)}>Изменить</button>
								<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={() => handleDeleteNode(node)}>Удалить</button>
							</div>
						</div>

						{#if node.pendingSubnets && node.pendingSubnets.length > 0}
							<div class="flex flex-wrap items-center justify-between gap-2 text-xs px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
								<span>Узел предлагает открыть подсети: <code>{node.pendingSubnets.join(', ')}</code></span>
								<div class="flex gap-2">
									<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => handleApproveSubnets(node, true)}>Одобрить</button>
									<button type="button" class="kl-btn kl-btn-sm" onclick={() => handleApproveSubnets(node, false)}>Отклонить</button>
								</div>
							</div>
						{/if}

						{#if editNode && editNode.id === node.id}
							<form class="flex flex-col gap-3 pt-3 border-t" style="border-color: var(--border);" onsubmit={handleSaveNode}>
								<div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
									<label class="flex flex-col gap-1 text-xs font-semibold">
										Имя
										<input class="kl-input" type="text" bind:value={editNodeName} required />
									</label>
									<label class="flex flex-col gap-1 text-xs font-semibold">
										Профиль видимости
										<select class="kl-input" bind:value={editNodeProfile}>
											<option value="admin_only">Только администрирование</option>
											<option value="hub_to_spoke">Хаб → Узел</option>
											<option value="bidirectional">Объединение подсетей (Site-to-Site)</option>
										</select>
									</label>
									<label class="flex flex-col gap-1 text-xs font-semibold">
										Виртуальная подсеть 1:1 (опционально)
										<input class="kl-input font-mono" type="text" placeholder="192.168.109.0/24" bind:value={editNodeVirtualSubnet} />
									</label>
								</div>
								<div class="flex flex-wrap gap-4">
									<label class="flex items-center gap-2 text-xs cursor-pointer">
										<input type="checkbox" bind:checked={editNodeEnabled} />
										<span>Узел активен</span>
									</label>
									{#if hub.allowSpokeToSpoke}
										<label class="flex items-center gap-2 text-xs cursor-pointer">
											<input type="checkbox" bind:checked={editNodeS2S} />
											<span>Spoke-to-Spoke</span>
										</label>
									{/if}
								</div>
								<div class="flex justify-end gap-2">
									<button type="button" class="kl-btn kl-btn-sm" onclick={() => (editNode = null)}>Отмена</button>
									<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Сохранить</button>
								</div>
							</form>
						{/if}
					</div>
				{/each}
			</div>
		{/if}
	{:else if status.role === 'spoke' && status.spoke}
		{@const sp = status.spoke}
		<div class="kl-card p-6 flex flex-col gap-4">
			<div class="flex flex-wrap items-start justify-between gap-3">
				<div>
					<div class="flex items-center gap-2 flex-wrap">
						<h2 class="text-base font-bold m-0">Подключено к Хабу «{sp.hubName}»</h2>
						<span class="kl-badge" class:kl-badge-ok={sp.online} class:kl-badge-warn={!sp.online}>
							{sp.online ? 'Онлайн' : 'Ожидание связи'}
						</span>
						<span class="kl-badge">{transportLabels[sp.transport] ?? sp.transport}</span>
					</div>
					<p class="text-xs m-0 mt-1" style="color: var(--text-muted);">
						Хаб: <code>{sp.hubHost}:{sp.port}</code> · IP узла: <code>{sp.nodeTunIp}</code> · Интерфейс: <code>{sp.ndmsIface || '—'}</code> · Профиль: <strong>{profileLabels[sp.profile] ?? sp.profile}</strong>
					</p>
				</div>
				<div class="flex flex-wrap gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={handleSpokeCheckin} disabled={busy}>Синхронизировать</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={handleDisconnectSpoke} disabled={busy}>Отключиться</button>
				</div>
			</div>

			{#if sp.lastError}
				<div class="text-xs px-3 py-2 rounded-md" style="background: var(--err-soft); color: var(--err);">
					Последняя ошибка синхронизации: {sp.lastError}
				</div>
			{/if}

			<div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs pt-2 border-t" style="border-color: var(--border);">
				<div>
					<div class="font-semibold mb-1">Доступные подсети Хаба</div>
					{#if sp.hubSubnets && sp.hubSubnets.length > 0}
						<code>{sp.hubSubnets.join(', ')}</code>
					{:else}
						<span style="color: var(--text-muted);">Нет</span>
					{/if}
				</div>
				<div>
					<div class="font-semibold mb-1">Подсети других филиалов (Spoke-to-Spoke)</div>
					{#if sp.remoteNodeSubnets && sp.remoteNodeSubnets.length > 0}
						<code>{sp.remoteNodeSubnets.join(', ')}</code>
					{:else}
						<span style="color: var(--text-muted);">Нет</span>
					{/if}
				</div>
			</div>

			<form class="flex flex-col gap-3 pt-3 border-t" style="border-color: var(--border);" onsubmit={handleUpdateSpoke}>
				<div class="flex flex-col gap-2">
					<span class="text-xs font-semibold">Открытые локальные подсети этого роутера</span>
					<div class="flex flex-wrap gap-2">
						{#each status.localSubnets ?? [] as sub (sub.cidr)}
							<label class="flex items-center gap-2 text-xs px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									checked={editSpokeSubnets.includes(sub.cidr)}
									onchange={() => (editSpokeSubnets = toggleSubnet(editSpokeSubnets, sub.cidr))}
								/>
								<span>{sub.name}</span>
								<code class="text-[11px]">{sub.cidr}</code>
							</label>
						{/each}
					</div>
				</div>

				<label class="flex items-center gap-2 text-xs cursor-pointer">
					<input type="checkbox" bind:checked={editSpokeAdmin} />
					<span>Разрешить удалённое администрирование (Keenetic и KeenLoom) из Хаба</span>
				</label>

				<div class="flex justify-end">
					<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Сохранить и применить</button>
				</div>
			</form>
		</div>
	{/if}
</div>

{#if inviteModalText}
	<div class="fixed inset-0 z-50 grid place-items-center p-4" style="background: rgba(0, 0, 0, 0.55);">
		<div class="kl-card w-full max-w-lg p-5 flex flex-col gap-3.5">
			<div class="flex items-center justify-between gap-2">
				<h3 class="text-sm font-bold m-0">{inviteModalTitle}</h3>
				<button type="button" class="kl-btn kl-btn-sm" onclick={() => (inviteModalText = '')}>Закрыть</button>
			</div>
			<p class="text-xs m-0" style="color: var(--text-muted);">
				Откройте вкладку <strong>«Хаб → Подключиться к хабу»</strong> на удалённом роутере и вставьте эту ссылку:
			</p>
			<textarea
				class="kl-input font-mono text-xs"
				rows="4"
				readonly
				value={inviteModalText}
			></textarea>
			<div class="flex justify-end gap-2">
				<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={() => copyText(inviteModalText)}>
					Копировать ссылку
				</button>
			</div>
		</div>
	</div>
{/if}
