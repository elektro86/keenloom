<script lang="ts">
	import { onMount } from 'svelte';
	import {
		api,
		APIError,
		type ExternalHostInfo,
		type HubDecodedInvite,
		type HubNodeView,
		type HubStatusView,
		type HubSuggestView
	} from '$lib/api';
	import { app } from '$lib/app.svelte';
	import InfoTip from '$lib/components/InfoTip.svelte';

	let loading = $state(true);
	let busy = $state(false);
	let status = $state<HubStatusView | null>(null);
	let suggest = $state<HubSuggestView | null>(null);

	// Автоопределение внешнего хоста (как в VK TURN)
	let hostInfo = $state<ExternalHostInfo | null>(null);
	let detectingHost = $state(false);

	// Нативные модалки (<dialog class="kl-dialog">)
	let createHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let joinHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let editHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let addNodeDlg = $state<HTMLDialogElement | undefined>(undefined);
	let editNodeDlg = $state<HTMLDialogElement | undefined>(undefined);
	let inviteDlg = $state<HTMLDialogElement | undefined>(undefined);

	// Табы модалок создания и редактирования Хаба (как в сервере VK TURN)
	let createTab = $state<'main' | 'net'>('main');
	let editTab = $state<'main' | 'net'>('main');

	// Форма создания / редактирования Хаба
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
		qwdtt: 'VK TURN (qWDTT / WDTT)',
		mrtt: 'VK TURN (MRTT)'
	};

	function openDialog(dlg: HTMLDialogElement | undefined) {
		if (dlg && !dlg.open) {
			dlg.showModal();
		}
	}

	function closeDialog(dlg: HTMLDialogElement | undefined) {
		if (dlg && dlg.open) {
			dlg.close();
		}
	}

	function onBackdropClick(e: MouseEvent, dlg: HTMLDialogElement | undefined) {
		if (e.target === dlg) {
			closeDialog(dlg);
		}
	}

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

	async function detectExternalHost(silentIfEmpty = false) {
		detectingHost = true;
		try {
			const info = await api.detectExternalHost();
			hostInfo = info;
			if (info.recommended) {
				if (!silentIfEmpty || !hubHost.trim()) {
					hubHost = info.recommended;
				}
				if (!silentIfEmpty) {
					app.notify(`Определён хост: ${info.recommended}`);
				}
			} else if (!silentIfEmpty) {
				app.notify('Не удалось определить внешний IP — укажите хост вручную');
			}
		} catch (e) {
			if (!silentIfEmpty) {
				app.notifyError(e instanceof APIError ? e.message : 'Ошибка определения внешнего IP');
			}
		} finally {
			detectingHost = false;
		}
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

	function openCreateHubModal() {
		createTab = 'main';
		if (suggest) {
			hubHost = hubHost || suggest.externalHost || '';
			hubSubnet = hubSubnet || suggest.hubSubnet || '10.188.0.1/24';
			hubEnableWG = suggest.hasWireGuard;
			if (!suggest.hasWireGuard) {
				hubEnableVKTurn = true;
			}
		}
		openDialog(createHubDlg);
		if (!hostInfo) {
			void detectExternalHost(true);
		}
	}

	function openEditHubModal() {
		editTab = 'main';
		openDialog(editHubDlg);
		if (!hostInfo) {
			void detectExternalHost(true);
		}
	}

	function openJoinHubModal() {
		decoded = null;
		openDialog(joinHubDlg);
	}

	function openAddNodeModal() {
		if (status?.hub) {
			newNodeTransport = status.hub.wgEnabled ? 'ndms-wg' : (status.hub.vkTurnEngine || 'qwdtt');
		}
		newNodeName = '';
		newNodeProfile = 'bidirectional';
		newNodeS2S = false;
		openDialog(addNodeDlg);
	}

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
			closeDialog(createHubDlg);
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
			closeDialog(editHubDlg);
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
			closeDialog(addNodeDlg);
			newNodeName = '';
			inviteModalTitle = `Ссылка подключения для «${res.node.name}»`;
			inviteModalText = res.invite;
			openDialog(inviteDlg);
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
			inviteModalTitle = `Ссылка подключения для «${node.name}»`;
			inviteModalText = res.invite;
			openDialog(inviteDlg);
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
		openDialog(editNodeDlg);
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
			closeDialog(editNodeDlg);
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
			closeDialog(joinHubDlg);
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
		<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
			<div class="kl-card p-6 flex flex-col justify-between gap-4">
				<div>
					<div class="flex items-center justify-between gap-2 mb-2">
						<div class="kl-label-row">
							<h2 class="text-[16px] font-bold m-0">Создать хаб</h2>
							<InfoTip text="Главный роутер (дома или в офисе с белым IP или KeenDNS / Netcraze), к которому подключаются остальные роутеры." />
						</div>
						<span class="kl-badge kl-badge-accent">Главный роутер</span>
					</div>
					<p class="text-sm m-0" style="color: var(--text-muted);">
						Разверните Хаб на основном роутере, чтобы объединить локальные подсети филиалов
						и получить удалённый доступ к настройке всех своих Keenetic из одного окна.
					</p>
				</div>
				<button
					type="button"
					class="kl-btn kl-btn-primary w-full"
					onclick={openCreateHubModal}
				>
					Создать хаб на этом роутере
				</button>
			</div>

			<div class="kl-card p-6 flex flex-col justify-between gap-4">
				<div>
					<div class="flex items-center justify-between gap-2 mb-2">
						<div class="kl-label-row">
							<h2 class="text-[16px] font-bold m-0">Подключиться к хабу</h2>
							<InfoTip text="Удалённый роутер (дача на модеме, роутер родителей или филиал). Может работать за серым IP (CGNAT) и не требует белого хоста." />
						</div>
						<span class="kl-badge">Удалённый узел</span>
					</div>
					<p class="text-sm m-0" style="color: var(--text-muted);">
						Подключите этот роутер к существующему Хабу по одной ссылке подключения
						<code class="mono">klhub://</code> — маршруты и права настроятся автоматически.
					</p>
				</div>
				<button
					type="button"
					class="kl-btn w-full"
					onclick={openJoinHubModal}
				>
					Подключиться по ссылке
				</button>
			</div>
		</div>
	{:else if status.role === 'hub' && status.hub}
		{@const hub = status.hub}
		<!-- Карточка Хаба -->
		<div class="kl-card p-5 flex flex-col gap-3">
			<div class="flex flex-wrap items-start justify-between gap-3">
				<div>
					<div class="flex items-center gap-2 flex-wrap">
						<h2 class="text-[16px] font-bold m-0">{hub.name}</h2>
						<span class="kl-badge kl-badge-ok">Хаб активен</span>
						{#if hub.wgEnabled}
							<span class="kl-badge mono">{hub.wgIface || 'WireGuard'} :{hub.wgListenPort}</span>
						{/if}
						{#if hub.vkTurnEnabled}
							<span class="kl-badge mono">VK TURN ({(hub.vkTurnEngine || 'qwdtt').toUpperCase()}) :{hub.vkTurnUdpPort}</span>
						{/if}
					</div>
					<p class="kl-hint m-0 mt-1">
						Внешний хост: <code class="mono">{hub.externalHost}</code> · Подсеть туннеля: <code class="mono">{hub.hubSubnet}</code> · Домашние подсети:
						{#if hub.localSubnets && hub.localSubnets.length > 0}
							<code class="mono">{hub.localSubnets.join(', ')}</code>
						{:else}
							<span>нет (только администрирование)</span>
						{/if}
					</p>
				</div>
				<div class="flex flex-wrap gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => void loadAll()} disabled={busy}>Обновить</button>
					<button type="button" class="kl-btn kl-btn-sm" onclick={openEditHubModal}>Настройки</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={handleDeleteHub} disabled={busy}>Удалить хаб</button>
				</div>
			</div>
		</div>

		<!-- Список узлов -->
		<div class="flex items-center justify-between gap-2">
			<div class="kl-label-row">
				<h3 class="text-sm font-bold m-0">Подключённые узлы ({hub.nodes.length})</h3>
				<InfoTip text="Каждый узел получает постоянный IP из подсети туннеля (10.188.0.X) для стабильного администрирования и маршрутизации." />
			</div>
			<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={openAddNodeModal}>
				+ Добавить узел
			</button>
		</div>

		{#if hub.nodes.length === 0}
			<div class="kl-card p-6 text-center text-sm" style="color: var(--text-muted);">
				Узлов пока нет. Нажмите <strong>«+ Добавить узел»</strong>, чтобы сгенерировать ссылку подключения для удалённого роутера.
			</div>
		{:else}
			<div class="flex flex-col gap-3">
				{#each hub.nodes as node (node.id)}
					<div class="kl-card p-4 flex flex-col gap-3">
						<div class="flex flex-wrap items-start justify-between gap-3">
							<div class="flex flex-col gap-1">
								<div class="flex items-center gap-2 flex-wrap">
									<span class="kl-status-dot" class:up={node.online}></span>
									<strong class="text-sm">{node.name}</strong>
									<code class="mono">{node.tunnelIp}</code>
									<span class="kl-badge">{transportLabels[node.transport] ?? node.transport}</span>
									<span class="kl-badge">{profileLabels[node.profile] ?? node.profile}</span>
									{#if !node.enabled}<span class="kl-badge kl-badge-warn">Выключен</span>{/if}
								</div>
								<div class="kl-hint flex flex-wrap gap-x-3 gap-y-1">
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
										<span>Подсети: <code class="mono">{node.approvedSubnets.join(', ')}</code></span>
									{/if}
									{#if node.virtualSubnet}
										<span>Виртуальная 1:1: <code class="mono">{node.virtualSubnet}</code></span>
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
										title="Прямой доступ к KeenLoom из локальной сети Хаба"
									>
										KeenLoom ↗
									</a>
									<a
										class="kl-btn kl-btn-sm"
										href="/api/modules/hub/nodes/{encodeURIComponent(node.id)}/proxy/keenloom/"
										target="_blank"
										rel="noopener noreferrer"
										title="Открыть KeenLoom через встроенный прокси Хаба (работает и при удалённом входе на главный роутер)"
									>
										Прокси ↗
									</a>
									<a
										class="kl-btn kl-btn-sm"
										href="http://{node.tunnelIp}:{node.meta?.ndmsHttpPort || 80}"
										target="_blank"
										rel="noopener noreferrer"
										title="Открыть веб-интерфейс Keenetic удалённого роутера"
									>
										Keenetic ↗
									</a>
								{/if}
								<button type="button" class="kl-btn kl-btn-sm" onclick={() => openNodeInvite(node)}>Ссылка</button>
								<button type="button" class="kl-btn kl-btn-sm" onclick={() => startEditNode(node)}>Изменить</button>
								<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={() => handleDeleteNode(node)}>Удалить</button>
							</div>
						</div>

						{#if node.pendingSubnets && node.pendingSubnets.length > 0}
							<div class="flex flex-wrap items-center justify-between gap-2 text-sm px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
								<span>Узел предлагает открыть подсети: <code class="mono">{node.pendingSubnets.join(', ')}</code></span>
								<div class="flex gap-2">
									<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => handleApproveSubnets(node, true)}>Одобрить</button>
									<button type="button" class="kl-btn kl-btn-sm" onclick={() => handleApproveSubnets(node, false)}>Отклонить</button>
								</div>
							</div>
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
						<h2 class="text-[16px] font-bold m-0">Подключено к Хабу «{sp.hubName}»</h2>
						<span class="kl-badge" class:kl-badge-ok={sp.online} class:kl-badge-warn={!sp.online}>
							{sp.online ? 'Онлайн' : 'Ожидание связи'}
						</span>
						<span class="kl-badge">{transportLabels[sp.transport] ?? sp.transport}</span>
					</div>
					<p class="kl-hint m-0 mt-1">
						Внешний хост Хаба: <code class="mono">{sp.hubHost}:{sp.port}</code> · IP узла: <code class="mono">{sp.nodeTunIp}</code> · Интерфейс: <code class="mono">{sp.ndmsIface || '—'}</code> · Доступ: <strong>{profileLabels[sp.profile] ?? sp.profile}</strong>
					</p>
				</div>
				<div class="flex flex-wrap gap-2">
					<button type="button" class="kl-btn kl-btn-sm" onclick={handleSpokeCheckin} disabled={busy}>Синхронизировать</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={handleDisconnectSpoke} disabled={busy}>Отключиться</button>
				</div>
			</div>

			{#if sp.lastError}
				<div class="text-sm px-3 py-2 rounded-md" style="background: var(--err-soft); color: var(--err);">
					Последняя ошибка синхронизации: {sp.lastError}
				</div>
			{/if}

			<div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-sm pt-2 border-t" style="border-color: var(--border);">
				<div>
					<div class="kl-label mb-1">Доступные подсети Хаба</div>
					{#if sp.hubSubnets && sp.hubSubnets.length > 0}
						<code class="mono">{sp.hubSubnets.join(', ')}</code>
					{:else}
						<span class="kl-hint">Нет</span>
					{/if}
				</div>
				<div>
					<div class="kl-label mb-1">Подсети других узлов (Spoke-to-Spoke)</div>
					{#if sp.remoteNodeSubnets && sp.remoteNodeSubnets.length > 0}
						<code class="mono">{sp.remoteNodeSubnets.join(', ')}</code>
					{:else}
						<span class="kl-hint">Нет</span>
					{/if}
				</div>
			</div>

			<form class="flex flex-col gap-3 pt-3 border-t" style="border-color: var(--border);" onsubmit={handleUpdateSpoke}>
				<div class="flex flex-col gap-2">
					<div class="kl-label-row">
						<span class="kl-label">Домашние подсети этого роутера</span>
						<InfoTip text="Устройства из выбранных сегментов станут видны со стороны Хаба (согласно режиму доступа узла на Хабе)." />
					</div>
					<div class="flex flex-wrap gap-2">
						{#each status.localSubnets ?? [] as sub (sub.cidr)}
							<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									checked={editSpokeSubnets.includes(sub.cidr)}
									onchange={() => (editSpokeSubnets = toggleSubnet(editSpokeSubnets, sub.cidr))}
								/>
								<span>{sub.name}</span>
								<code class="mono">{sub.cidr}</code>
							</label>
						{/each}
					</div>
				</div>

				<label class="flex items-center gap-2 text-sm cursor-pointer">
					<input type="checkbox" bind:checked={editSpokeAdmin} />
					<span>Разрешить удалённое администрирование (Keenetic и KeenLoom) из Хаба</span>
					<InfoTip text="Открывает доступ к веб-интерфейсу Keenetic и панели KeenLoom этого роутера только со стороны туннеля Хаба." />
				</label>

				<div class="flex justify-end">
					<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Сохранить и применить</button>
				</div>
			</form>
		</div>
	{/if}
</div>

<!-- Модалка: Создать хаб (2 таба как в создании сервера VK TURN) -->
<dialog
	bind:this={createHubDlg}
	aria-labelledby="createHubTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(620px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, createHubDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="createHubTitle" class="text-[16px] font-bold m-0">Создать хаб</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(createHubDlg)}>✕</button>
	</div>
	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы создания хаба">
		<button type="button" role="tab" class="kl-tab" aria-selected={createTab === 'main'} onclick={() => (createTab = 'main')}>Основные</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={createTab === 'net'} onclick={() => (createTab = 'net')}>Сеть и порты</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleCreateHub}>
		<div class="kl-dialog-body">
			{#if createTab === 'main'}
				{#if status && !status.hasWireGuard}
					<div class="text-sm px-3 py-2.5 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
						В прошивке KeeneticOS не обнаружен системный компонент <strong>«WireGuard VPN»</strong>.
						Установите его в веб-интерфейсе Keenetic («Параметры системы → Изменить набор компонентов»)
						или выберите транспорт <strong>VK TURN</strong> на вкладке «Сеть и порты».
					</div>
				{/if}

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Общее и доступ</span>
					</div>
					<div class="flex flex-col gap-1.5">
						<label for="createHubName" class="kl-label">Имя хаба</label>
						<input id="createHubName" class="kl-input" type="text" bind:value={hubName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="createHubHost" class="kl-label">Внешний хост (IP или KeenDNS / Netcraze)</label>
							<InfoTip text="Адрес роутера, который подставляется в ссылки подключения узлов." />
						</div>
						<div class="flex gap-2">
							<input
								id="createHubHost"
								class="kl-input mono flex-1"
								type="text"
								placeholder="109.106.138.237 или home.keenetic.pro"
								bind:value={hubHost}
								required
							/>
							<button
								type="button"
								class="kl-btn whitespace-nowrap"
								disabled={detectingHost}
								onclick={() => detectExternalHost(false)}
							>
								{detectingHost ? 'Поиск…' : 'Определить IP'}
							</button>
						</div>
						{#if hostInfo && hostInfo.candidates?.length > 0}
							<div class="flex flex-wrap gap-1.5 mt-0.5">
								{#each hostInfo.candidates as cand (cand.value)}
									<button
										type="button"
										class="kl-btn kl-btn-sm mono"
										style={hubHost === cand.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
										onclick={() => (hubHost = cand.value)}
									>{cand.label}: {cand.value}</button>
								{/each}
							</div>
						{/if}
						{#if hostInfo?.behindNat}
							<span class="kl-hint" style="color: var(--warn);">
								Внимание: на WAN-интерфейсе серый IP ({hostInfo.wanIp}) — возможен CGNAT или двойной NAT.
							</span>
						{/if}
					</div>
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Домашние подсети и политики</span>
					</div>
					<div class="flex flex-col gap-2">
						<div class="kl-label-row">
							<span class="kl-label">Домашние подсети Хаба</span>
							<InfoTip text="Выберите локальные сегменты этого роутера (обычно Bridge0 / Home), которые будут доступны узлам с режимом «Объединение подсетей»." />
						</div>
						<div class="flex flex-wrap gap-2">
							{#each suggest?.localSubnets ?? status?.localSubnets ?? [] as sub (sub.cidr)}
								<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
									<input
										type="checkbox"
										checked={hubSelectedSubnets.includes(sub.cidr)}
										onchange={() => (hubSelectedSubnets = toggleSubnet(hubSelectedSubnets, sub.cidr))}
									/>
									<span>{sub.name}{#if sub.description} ({sub.description}){/if}</span>
									<code class="mono">{sub.cidr}</code>
								</label>
							{/each}
						</div>
					</div>

					<div class="flex flex-col gap-2.5 pt-1">
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAutoApprove} />
							<span>Автоматически принимать подсети от узлов</span>
							<InfoTip text="Маршруты к локальным сетям подключённого узла применяются сразу. Если выключить — потребуется нажать «Одобрить» на Хабе." />
						</label>
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAllowS2S} />
							<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
							<InfoTip text="Позволяет подключённым филиалам (например, Даче и Офису) видеть подсети друг друга через Хаб, если у обоих узлов включён этот флаг." />
						</label>
					</div>
				</div>
			{:else}
				<div class="kl-section">
					<div class="kl-section-head">
						<div class="kl-label-row">
							<span class="kl-section-title">Транспорты</span>
							<InfoTip text="Можно включить оба транспорта одновременно: обычные роутеры подключатся напрямую через ядерный WireGuard, а модем с белыми списками — через VK TURN." />
						</div>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="p-3.5 rounded-lg border flex flex-col gap-2" style="border-color: var(--border); background: var(--surface);">
							<label class="flex items-center gap-2 kl-label cursor-pointer">
								<input type="checkbox" bind:checked={hubEnableWG} />
								<span>WireGuard (KeeneticOS)</span>
								<InfoTip text="Нативный ядерный WireGuard прошивки KeeneticOS (поддерживает обфускацию ASC). 0 лишних бинарников и минимальная нагрузка на CPU." />
							</label>
							<p class="kl-hint m-0">Для обычных роутеров без белых списков.</p>
							{#if hubEnableWG}
								<label class="flex flex-col gap-1 kl-label">
									UDP-порт
									<input class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubWGPort} required />
								</label>
							{/if}
						</div>
						<div class="p-3.5 rounded-lg border flex flex-col gap-2" style="border-color: var(--border); background: var(--surface);">
							<label class="flex items-center gap-2 kl-label cursor-pointer">
								<input type="checkbox" bind:checked={hubEnableVKTurn} />
								<span>VK TURN</span>
								<InfoTip text="Обход мобильных белых списков и DPI через VK Teams. Переиспользует установленные ядра qWDTT / MRTT." />
							</label>
							<p class="kl-hint m-0">Для модемов, DPI и белых списков.</p>
							{#if hubEnableVKTurn}
								<div class="grid grid-cols-2 gap-2">
									<label class="flex flex-col gap-1 kl-label">
										Движок
										<select class="kl-select" bind:value={hubVKTurnEngine}>
											<option value="qwdtt">qWDTT / WDTT</option>
											<option value="mrtt">MRTT</option>
										</select>
									</label>
									<label class="flex flex-col gap-1 kl-label">
										UDP-порт
										<input class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubVKTurnPort} required />
									</label>
								</div>
							{/if}
						</div>
					</div>
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Порты и подсеть</span>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="createHubSubnet" class="kl-label">Подсеть туннеля</label>
								<InfoTip text="Внутренняя подсеть туннеля для узлов Хаба. Хаб получает адрес .1, а каждый узел — постоянный IP (.2, .3…)." />
							</div>
							<input id="createHubSubnet" class="kl-input mono" type="text" bind:value={hubSubnet} required />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="createHubCtrlPort" class="kl-label">Порт управления (Control API)</label>
								<InfoTip text="Внутренний HTTPS-порт, доступный ТОЛЬКО из туннеля Хаба (снаружи закрыт). По нему узлы автоматически передают свои подсети и статус." />
							</div>
							<input id="createHubCtrlPort" class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubCtrlPort} required />
						</div>
					</div>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(createHubDlg)}>Отмена</button>
			<div class="flex gap-2">
				{#if createTab === 'main'}
					<button type="button" class="kl-btn" onclick={() => (createTab = 'net')}>Сеть и порты →</button>
				{/if}
				<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
					{busy ? 'Создание…' : 'Создать хаб'}
				</button>
			</div>
		</div>
	</form>
</dialog>

<!-- Модалка: Подключиться к хабу -->
<dialog
	bind:this={joinHubDlg}
	aria-labelledby="joinHubTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(600px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, joinHubDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="joinHubTitle" class="text-[16px] font-bold m-0">Подключиться к хабу</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(joinHubDlg)}>✕</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleConnectSpoke}>
		<div class="kl-dialog-body">
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Ссылка подключения</span>
				</div>
				<div class="flex flex-col gap-2">
					<div class="kl-label-row">
						<label for="inviteBox" class="kl-label">Ссылка (<code class="mono">klhub://…</code>)</label>
						<InfoTip text="Создайте узел на главном роутере (Хабе), скопируйте ссылку klhub:// и вставьте сюда." />
					</div>
					<div class="flex flex-col sm:flex-row gap-2">
						<input
							id="inviteBox"
							class="kl-input mono flex-1"
							type="text"
							placeholder="klhub://eyJ2IjoxLC..."
							bind:value={inviteInput}
							required
						/>
						<button type="button" class="kl-btn" disabled={busy || !inviteInput.trim()} onclick={handleDecodeInvite}>
							Проверить
						</button>
					</div>
				</div>
			</div>

			{#if decoded}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Параметры и домашние подсети</span>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-sm">
						<div><span class="kl-hint">Хаб:</span> <strong>{decoded.invite.hubName}</strong> (<code class="mono">{decoded.invite.host}:{decoded.invite.port}</code>)</div>
						<div><span class="kl-hint">Транспорт:</span> <strong>{transportLabels[decoded.invite.transport] ?? decoded.invite.transport}</strong></div>
						<div><span class="kl-hint">IP узла:</span> <code class="mono">{decoded.invite.nodeTunIp}</code></div>
						<div><span class="kl-hint">Доступ узла:</span> <strong>{profileLabels[decoded.invite.profile] ?? decoded.invite.profile}</strong></div>
					</div>

					{#if decoded.conflictingCidrs && decoded.conflictingCidrs.length > 0}
						<div class="text-sm px-3 py-2.5 rounded-md flex flex-col gap-2" style="background: var(--warn-soft); color: var(--warn);">
							<div>
								<strong>Совпадение подсетей:</strong> <code class="mono">{decoded.conflictingCidrs.join(', ')}</code> совпадает с подсетью Хаба.
								Для прямого доступа смените LAN-подсеть на одном роутере, оставьте только администрирование по <code class="mono">{decoded.invite.nodeTunIp}</code>, либо задайте виртуальную подсеть 1:1.
							</div>
							{#if decoded.suggestedVirtualSubnet}
								<div class="flex flex-wrap items-center gap-2">
									<input
										class="kl-input mono w-48"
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
						<div class="kl-label-row">
							<span class="kl-label">Домашние подсети этого роутера</span>
							<InfoTip text="Узел автоматически передаст выбранные подсети Хабу сразу после подключения." />
						</div>
						<div class="flex flex-wrap gap-2">
							{#each decoded.localSubnets ?? [] as sub (sub.cidr)}
								{@const isConflict = decoded.conflictingCidrs?.includes(sub.cidr) ?? false}
								<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
									<input
										type="checkbox"
										disabled={isConflict}
										checked={spokeSelectedSubnets.includes(sub.cidr)}
										onchange={() => (spokeSelectedSubnets = toggleSubnet(spokeSelectedSubnets, sub.cidr))}
									/>
									<span>{sub.name}</span>
									<code class="mono">{sub.cidr}</code>
									{#if isConflict}<span class="kl-badge kl-badge-warn">Конфликт</span>{/if}
								</label>
							{/each}
						</div>
					</div>

					<label class="flex items-center gap-2 text-sm cursor-pointer">
						<input type="checkbox" bind:checked={spokeAllowAdmin} />
						<span>Разрешить удалённое администрирование (Keenetic и KeenLoom) из Хаба</span>
						<InfoTip text="Позволит открывать веб-интерфейс Keenetic и панель KeenLoom этого роутера прямо с карточки узла на Хабе." />
					</label>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(joinHubDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy || !decoded}>
				{busy ? 'Подключение…' : 'Подключиться к Хабу'}
			</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Настройки Хаба (2 таба как в редактировании сервера VK TURN) -->
<dialog
	bind:this={editHubDlg}
	aria-labelledby="editHubTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(600px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, editHubDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="editHubTitle" class="text-[16px] font-bold m-0">Настройки Хаба</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(editHubDlg)}>✕</button>
	</div>
	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы настроек хаба">
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'main'} onclick={() => (editTab = 'main')}>Основные</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'net'} onclick={() => (editTab = 'net')}>Сеть и порты</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleUpdateHub}>
		<div class="kl-dialog-body">
			{#if editTab === 'main'}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Общее и доступ</span>
					</div>
					<div class="flex flex-col gap-1.5">
						<label for="editHubName" class="kl-label">Имя хаба</label>
						<input id="editHubName" class="kl-input" type="text" bind:value={hubName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editHubHost" class="kl-label">Внешний хост (IP или KeenDNS / Netcraze)</label>
							<InfoTip text="Адрес роутера, который подставляется в ссылки подключения узлов." />
						</div>
						<div class="flex gap-2">
							<input id="editHubHost" class="kl-input mono flex-1" type="text" bind:value={hubHost} required />
							<button
								type="button"
								class="kl-btn whitespace-nowrap"
								disabled={detectingHost}
								onclick={() => detectExternalHost(false)}
							>
								{detectingHost ? 'Поиск…' : 'Определить IP'}
							</button>
						</div>
						{#if hostInfo && hostInfo.candidates?.length > 0}
							<div class="flex flex-wrap gap-1.5 mt-0.5">
								{#each hostInfo.candidates as cand (cand.value)}
									<button
										type="button"
										class="kl-btn kl-btn-sm mono"
										style={hubHost === cand.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
										onclick={() => (hubHost = cand.value)}
									>{cand.label}: {cand.value}</button>
								{/each}
							</div>
						{/if}
					</div>
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Домашние подсети и политики</span>
					</div>
					<div class="flex flex-wrap gap-2">
						{#each status?.localSubnets ?? [] as sub (sub.cidr)}
							<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									checked={hubSelectedSubnets.includes(sub.cidr)}
									onchange={() => (hubSelectedSubnets = toggleSubnet(hubSelectedSubnets, sub.cidr))}
								/>
								<span>{sub.name}</span>
								<code class="mono">{sub.cidr}</code>
							</label>
						{/each}
					</div>
					<div class="flex flex-col gap-2.5 pt-1">
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAutoApprove} />
							<span>Автоматически принимать подсети от узлов</span>
							<InfoTip text="Новые подсети от узлов применяются автоматически без ручного подтверждения." />
						</label>
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAllowS2S} />
							<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
							<InfoTip text="Глобальное разрешение на обмен трафиком между подсетями разных филиалов через Хаб." />
						</label>
					</div>
				</div>
			{:else}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Порты и подсеть</span>
					</div>
					{#if status?.hub?.wgEnabled}
						<label class="flex flex-col gap-1.5 kl-label">
							UDP-порт WireGuard (KeeneticOS)
							<input class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubWGPort} required />
						</label>
					{/if}
					<div class="kl-hint">
						Подсеть туннеля: <code class="mono">{hubSubnet}</code> · Порт управления: <code class="mono">{status?.hub?.controlPort}</code>
					</div>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(editHubDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>Сохранить</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Добавить узел -->
<dialog
	bind:this={addNodeDlg}
	aria-labelledby="addNodeTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(540px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, addNodeDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="addNodeTitle" class="text-[16px] font-bold m-0">Добавить узел</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(addNodeDlg)}>✕</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleAddNode}>
		<div class="kl-dialog-body">
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Параметры узла</span>
				</div>
				<label class="flex flex-col gap-1.5 kl-label">
					Имя узла
					<input class="kl-input" type="text" placeholder="Дача / Родители / Офис" bind:value={newNodeName} required />
				</label>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="newNodeTr" class="kl-label">Транспорт</label>
						<InfoTip text="Выберите WireGuard для обычного провайдера или VK TURN для модема с белыми списками и DPI." />
					</div>
					<select id="newNodeTr" class="kl-select" bind:value={newNodeTransport}>
						{#if status?.hub?.wgEnabled}
							<option value="ndms-wg">WireGuard (KeeneticOS)</option>
						{/if}
						{#if status?.hub?.vkTurnEnabled}
							<option value={status.hub.vkTurnEngine || 'qwdtt'}>VK TURN ({(status.hub.vkTurnEngine || 'qwdtt').toUpperCase()})</option>
						{/if}
					</select>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="newNodeProf" class="kl-label">Доступ узла</label>
						<InfoTip text="«Только администрирование» — доступ только к UI роутера (безопасно для роутеров родственников). «Хаб → Узел» — только вы видите их сеть. «Объединение подсетей» — полная двусторонняя видимость." />
					</div>
					<select id="newNodeProf" class="kl-select" bind:value={newNodeProfile}>
						<option value="admin_only">Только администрирование</option>
						<option value="hub_to_spoke">Хаб → Узел (односторонний)</option>
						<option value="bidirectional">Объединение подсетей (Site-to-Site)</option>
					</select>
				</div>
				{#if status?.hub?.allowSpokeToSpoke && newNodeProfile === 'bidirectional'}
					<label class="flex items-center gap-2 text-sm cursor-pointer">
						<input type="checkbox" bind:checked={newNodeS2S} />
						<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
					</label>
				{/if}
			</div>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(addNodeDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>Создать и получить ссылку</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Редактировать узел -->
<dialog
	bind:this={editNodeDlg}
	aria-labelledby="editNodeTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(540px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, editNodeDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="editNodeTitle" class="text-[16px] font-bold m-0">Настройки узла</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(editNodeDlg)}>✕</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleSaveNode}>
		<div class="kl-dialog-body">
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Общее и доступ</span>
				</div>
				<label class="flex flex-col gap-1.5 kl-label">
					Имя узла
					<input class="kl-input" type="text" bind:value={editNodeName} required />
				</label>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editNodeProf" class="kl-label">Доступ узла</label>
						<InfoTip text="Смена режима доступа мгновенно обновляет правила фаервола и маршруты без пересоздания узла." />
					</div>
					<select id="editNodeProf" class="kl-select" bind:value={editNodeProfile}>
						<option value="admin_only">Только администрирование</option>
						<option value="hub_to_spoke">Хаб → Узел (односторонний)</option>
						<option value="bidirectional">Объединение подсетей (Site-to-Site)</option>
					</select>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editNodeVS" class="kl-label">Виртуальная подсеть 1:1 (опционально)</label>
						<InfoTip text="Используется при совпадении домашних подсетей (например 192.168.1.0/24 на обоих роутерах): устройства узла станут видны под новым префиксом с тем же последним октетом." />
					</div>
					<input id="editNodeVS" class="kl-input mono" type="text" placeholder="192.168.109.0/24" bind:value={editNodeVirtualSubnet} />
				</div>
				<div class="flex flex-col gap-2.5 pt-1">
					<label class="flex items-center gap-2 text-sm cursor-pointer">
						<input type="checkbox" bind:checked={editNodeEnabled} />
						<span>Узел активен</span>
					</label>
					{#if status?.hub?.allowSpokeToSpoke}
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={editNodeS2S} />
							<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
						</label>
					{/if}
				</div>
			</div>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(editNodeDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>Сохранить</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Ссылка подключения узла -->
<dialog
	bind:this={inviteDlg}
	aria-labelledby="inviteDlgTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(520px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, inviteDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="inviteDlgTitle" class="text-[16px] font-bold m-0">{inviteModalTitle}</h2>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(inviteDlg)}>✕</button>
	</div>
	<div class="kl-dialog-body">
		<p class="kl-hint m-0">
			Откройте вкладку <strong>«Хаб → Подключиться к хабу»</strong> на удалённом роутере и вставьте эту ссылку подключения:
		</p>
		<textarea class="kl-input mono" rows="4" readonly value={inviteModalText}></textarea>
	</div>
	<div class="kl-dialog-footer">
		<button type="button" class="kl-btn" onclick={() => closeDialog(inviteDlg)}>Закрыть</button>
		<button type="button" class="kl-btn kl-btn-primary" onclick={() => copyText(inviteModalText)}>
			Копировать ссылку
		</button>
	</div>
</dialog>
