<script lang="ts">
	import { onMount } from 'svelte';
	import {
		api,
		APIError,
		type HubDecodedInvite,
		type HubNodeView
	} from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { hubStore } from '$lib/hub.svelte';
	import InfoTip from '$lib/components/InfoTip.svelte';

	let busy = $state(false);
	let detectingHost = $state(false);

	const status = $derived(hubStore.status);
	const suggest = $derived(hubStore.suggest);
	const hostInfo = $derived(hubStore.hostInfo);
	const initialLoading = $derived(!hubStore.loaded);

	// Нативные модалки (<dialog class="kl-dialog">)
	let createHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let joinHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let editHubDlg = $state<HTMLDialogElement | undefined>(undefined);
	let addNodeDlg = $state<HTMLDialogElement | undefined>(undefined);
	let editNodeDlg = $state<HTMLDialogElement | undefined>(undefined);
	let inviteDlg = $state<HTMLDialogElement | undefined>(undefined);
	let logDlg = $state<HTMLDialogElement | undefined>(undefined);
	let logPreEl = $state<HTMLPreElement | undefined>(undefined);

	let logLines = $state<string[]>([]);
	let logLoading = $state(false);
	let logOpen = $state(false);
	let logTimer: ReturnType<typeof setInterval> | null = null;

	// Табы модалок создания и редактирования Хаба
	let createTab = $state<'main' | 'net'>('main');
	let editTab = $state<'main' | 'net'>('main');

	// Форма создания / редактирования Хаба
	let hubName = $state('Основной хаб');
	let hubHost = $state('');
	let hubSubnet = $state('10.100.0.1/24');
	let hubWGPort = $state(51820);
	let hubEnableASC = $state(true);
	let hubCtrlPort = $state(9443);
	let hubAutoApprove = $state(true);
	let hubAllowS2S = $state(false);
	let hubSelectedSubnets = $state<string[]>([]);

	// Форма подключения узла (Spoke)
	let inviteInput = $state('');
	let decoded = $state<HubDecodedInvite | null>(null);
	let spokeSelectedSubnets = $state<string[]>([]);
	let spokeAllowAdmin = $state(true);
	let spokeUseVirtual = $state(false);
	let spokeVirtualSubnet = $state('');
	let spokeRouteMode = $state<'direct' | 'tunnel'>('direct');
	let spokeViaExitIface = $state('');
	let spokeEndpointOverride = $state('');

	// Форма добавления узла на Хабе
	let newNodeName = $state('');
	let newNodeProfile = $state<'admin_only' | 'hub_to_spoke' | 'bidirectional'>('bidirectional');
	let newNodeS2S = $state(false);

	// Модалка ссылки подключения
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
		hub_to_spoke: 'Хаб → Узел',
		bidirectional: 'Объединение подсетей'
	};

	const profileTip =
		'• Только администрирование — доступ только к веб-панелям и SSH роутера, локальные сети изолированы.\n• Хаб → Узел — доступ к подсети узла со стороны Хаба.\n• Объединение подсетей — двусторонняя маршрутизация между сетями.';

	const routeModeTip =
		'• Напрямую — подключение к внешнему хосту Хаба.\n• Через туннель — подключение поверх активного клиентского туннеля (например, VK TURN).';

	function openDialog(dlg: HTMLDialogElement | undefined) {
		if (dlg && !dlg.open) dlg.showModal();
	}

	function closeDialog(dlg: HTMLDialogElement | undefined) {
		if (dlg && dlg.open) dlg.close();
	}

	function onBackdropClick(e: MouseEvent, dlg: HTMLDialogElement | undefined) {
		if (e.target === dlg) closeDialog(dlg);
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

	function syncFormFromStore() {
		const st = hubStore.status;
		const sug = hubStore.suggest;
		if (!st || !st.role) {
			if (sug) {
				hubHost = sug.externalHost || '';
				hubSubnet = sug.hubSubnet || '10.100.0.1/24';
				hubWGPort = sug.wgPort || 51820;
				hubCtrlPort = sug.controlPort || 9443;
				const br0 = sug.localSubnets?.find((s) => s.name === 'Bridge0');
				hubSelectedSubnets = br0 ? [br0.cidr] : [];
			}
		} else if (st.role === 'hub' && st.hub) {
			hubName = st.hub.name;
			hubHost = st.hub.externalHost;
			hubSubnet = st.hub.hubSubnet;
			hubWGPort = st.hub.wgListenPort || 51820;
			hubEnableASC = Boolean(st.hub.wgAsc && (st.hub.wgAsc.jc || st.hub.wgAsc.s1 || st.hub.wgAsc.h1));
			hubAutoApprove = st.hub.autoApproveSubnets;
			hubAllowS2S = st.hub.allowSpokeToSpoke;
			hubSelectedSubnets = [...(st.hub.localSubnets ?? [])];
		} else if (st.role === 'spoke' && st.spoke) {
			editSpokeSubnets = [...(st.spoke.localSubnets ?? [])];
			editSpokeAdmin = st.spoke.allowRemoteAdmin;
			editSpokeVirtual = st.spoke.virtualSubnet || '';
		}
	}

	async function refreshSilent(syncForms = false) {
		const prevRole = hubStore.status?.role ?? '';
		try {
			await hubStore.refresh();
			if (syncForms || (hubStore.status?.role ?? '') !== prevRole) {
				syncFormFromStore();
			}
		} catch (err) {
			app.notifyError(errMsg(err));
		}
	}

	onMount(() => {
		syncFormFromStore();
		void hubStore
			.ensureLoaded()
			.then(() => syncFormFromStore())
			.catch((err) => app.notifyError(errMsg(err)));
		const offUpd = app.onSSE('hub.updated', () => {
			void refreshSilent(false);
		});
		const offNode = app.onSSE('hub.node.changed', () => {
			void refreshSilent(false);
		});
		const pollTimer = setInterval(() => {
			if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;
			if (!hubStore.status?.role) return;
			void hubStore.refresh().catch(() => {});
		}, 20_000);
		return () => {
			offUpd();
			offNode();
			clearInterval(pollTimer);
			stopLogPolling();
		};
	});

	async function detectExternalHost(silentIfEmpty = false) {
		detectingHost = true;
		try {
			const info = await api.detectExternalHost();
			hubStore.setHostInfo(info);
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

	function openCreateHubModal() {
		createTab = 'main';
		syncFormFromStore();
		openDialog(createHubDlg);
		if (!hostInfo) void detectExternalHost(true);
	}

	function openEditHubModal() {
		editTab = 'main';
		syncFormFromStore();
		openDialog(editHubDlg);
		if (!hostInfo) void detectExternalHost(true);
	}

	function openJoinHubModal() {
		decoded = null;
		spokeRouteMode = 'direct';
		spokeViaExitIface = '';
		spokeEndpointOverride = '';
		openDialog(joinHubDlg);
	}

	function openAddNodeModal() {
		newNodeName = '';
		newNodeProfile = 'bidirectional';
		newNodeS2S = false;
		openDialog(addNodeDlg);
	}

	async function handleCreateHub(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			const next = await api.hubCreate({
				name: hubName.trim(),
				externalHost: hubHost.trim(),
				hubSubnet: hubSubnet.trim(),
				controlPort: Number(hubCtrlPort),
				localSubnets: hubSelectedSubnets,
				autoApproveSubnets: hubAutoApprove,
				allowSpokeToSpoke: hubAllowS2S,
				wgListenPort: Number(hubWGPort),
				enableAsc: hubEnableASC
			});
			hubStore.setStatus(next);
			syncFormFromStore();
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
			const next = await api.hubUpdate({
				name: hubName.trim(),
				externalHost: hubHost.trim(),
				localSubnets: hubSelectedSubnets,
				hasLocalSubnets: true,
				autoApproveSubnets: hubAutoApprove,
				allowSpokeToSpoke: hubAllowS2S,
				wgListenPort: Number(hubWGPort),
				enableAsc: hubEnableASC
			});
			hubStore.setStatus(next);
			syncFormFromStore();
			closeDialog(editHubDlg);
			app.notifySuccess('Настройки Хаба обновлены');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDeleteHub() {
		if (!confirm('Удалить Хаб, все узлы, интерфейс и маршруты Хаба на этом роутере?')) return;
		busy = true;
		try {
			await api.hubDelete();
			app.notifySuccess('Хаб удалён');
			await refreshSilent();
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
				profile: newNodeProfile,
				allowSpokeToSpoke: newNodeS2S
			});
			closeDialog(addNodeDlg);
			newNodeName = '';
			inviteModalTitle = `Ссылка подключения — ${res.node.name}`;
			inviteModalText = res.invite;
			openDialog(inviteDlg);
			app.notifySuccess(`Узел «${res.node.name}» добавлен`);
			await refreshSilent();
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
			inviteModalTitle = `Ссылка подключения — ${node.name}`;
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
			await refreshSilent();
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
			app.notifySuccess(approve ? 'Подсети одобрены' : 'Запрос отклонён');
			await refreshSilent();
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
			await refreshSilent();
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
			spokeVirtualSubnet = decoded.suggestedVirtualSubnet || '';
			spokeUseVirtual = Boolean(decoded.conflictingCidrs?.length && decoded.suggestedVirtualSubnet);
			spokeEndpointOverride = decoded.invite.hubLanIp || '';
			if (decoded.availableExits && decoded.availableExits.length > 0 && !spokeViaExitIface) {
				spokeViaExitIface = decoded.availableExits[0].ndmsIface;
			}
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
			const selectedExit = decoded?.availableExits?.find((x) => x.ndmsIface === spokeViaExitIface);
			const next = await api.hubConnectSpoke({
				invite: inviteInput.trim(),
				localSubnets: spokeSelectedSubnets,
				allowRemoteAdmin: spokeAllowAdmin,
				virtualSubnet: spokeUseVirtual && spokeVirtualSubnet.trim() ? spokeVirtualSubnet.trim() : undefined,
				viaExitIface: spokeRouteMode === 'tunnel' ? spokeViaExitIface : undefined,
				viaExitName: spokeRouteMode === 'tunnel' ? selectedExit?.name : undefined,
				endpointOverride: spokeRouteMode === 'tunnel' ? spokeEndpointOverride.trim() : undefined
			});
			hubStore.setStatus(next);
			syncFormFromStore();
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
			const next = await api.hubUpdateSpoke({
				localSubnets: editSpokeSubnets,
				hasLocalSubnets: true,
				allowRemoteAdmin: editSpokeAdmin,
				virtualSubnet: editSpokeVirtual.trim()
			});
			hubStore.setStatus(next);
			syncFormFromStore();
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
			const next = await api.hubTriggerCheckin();
			hubStore.setStatus(next);
			syncFormFromStore();
			app.notifySuccess('Синхронизация выполнена');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleDisconnectSpoke() {
		if (!confirm('Отключиться от Хаба и удалить интерфейс и маршруты?')) return;
		busy = true;
		try {
			await api.hubDisconnectSpoke();
			app.notifySuccess('Роутер отключён от Хаба');
			await refreshSilent();
			void app.refreshComponents();
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function copyText(text: string) {
		try {
			if (navigator.clipboard && window.isSecureContext) {
				await navigator.clipboard.writeText(text);
				app.notifySuccess('Скопировано в буфер обмена');
				return;
			}
		} catch {
			// fallback ниже для HTTP-сессий на роутере
		}
		try {
			// Важно: внутри открытого нативного <dialog> фон (document.body) inert,
			// поэтому временный textarea нужно монтировать внутрь активного dialog[open].
			const host = (document.querySelector('dialog[open]') as HTMLElement | null) ?? document.body;
			const ta = document.createElement('textarea');
			ta.value = text;
			ta.setAttribute('readonly', '');
			ta.style.position = 'fixed';
			ta.style.opacity = '0';
			ta.style.pointerEvents = 'none';
			ta.style.left = '0';
			ta.style.top = '0';
			host.appendChild(ta);
			ta.focus();
			ta.select();
			ta.setSelectionRange(0, text.length);
			const ok = document.execCommand('copy');
			host.removeChild(ta);
			if (ok) {
				app.notifySuccess('Скопировано в буфер обмена');
				return;
			}
		} catch {
			// ignore
		}
		app.notifyError('Не удалось скопировать — выделите текст вручную');
	}

	function stopLogPolling() {
		logOpen = false;
		if (logTimer) {
			clearInterval(logTimer);
			logTimer = null;
		}
	}

	async function openLogsModal() {
		openDialog(logDlg);
		logOpen = true;
		await refreshLogs();
		if (!logTimer) {
			logTimer = setInterval(() => {
				if (logOpen && logDlg?.open) {
					void refreshLogs(true);
				} else {
					stopLogPolling();
				}
			}, 2000);
		}
	}

	async function refreshLogs(silent = false) {
		if (!silent) logLoading = true;
		try {
			const res = await api.hubLogs(250);
			logLines = res.lines ?? [];
			queueMicrotask(() => {
				if (logPreEl) logPreEl.scrollTop = logPreEl.scrollHeight;
			});
		} catch (err) {
			if (!silent) app.notifyError(errMsg(err));
		} finally {
			if (!silent) logLoading = false;
		}
	}
</script>

<div class="flex flex-col gap-4 max-w-5xl">
	{#if initialLoading}
		<div class="kl-card p-6 text-sm" style="color: var(--text-muted);">Загрузка…</div>
	{:else if !status || !status.role}
		<!-- Выбор роли -->
		<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
			<div class="kl-card p-5 flex flex-col justify-between gap-4">
				<div>
					<div class="flex items-center justify-between gap-2 mb-2">
						<div class="kl-label-row">
							<h2 class="text-[16px] font-bold m-0">Создать хаб</h2>
							<InfoTip text="Главный роутер с белым IP или KeenDNS / Netcraze, принимающий подключения остальных роутеров." />
						</div>
						<span class="kl-badge kl-badge-accent">Сервер Хаба</span>
					</div>
					<p class="kl-hint m-0">
						Объединение локальных подсетей роутеров и централизованное удалённое администрирование.
					</p>
				</div>
				<button type="button" class="kl-btn kl-btn-primary w-full" onclick={openCreateHubModal}>
					Создать хаб
				</button>
			</div>

			<div class="kl-card p-5 flex flex-col justify-between gap-4">
				<div>
					<div class="flex items-center justify-between gap-2 mb-2">
						<div class="kl-label-row">
							<h2 class="text-[16px] font-bold m-0">Подключиться к хабу</h2>
							<InfoTip text="Удалённый роутер. Может работать за CGNAT и подключаться напрямую или поверх туннеля VK TURN." />
						</div>
						<span class="kl-badge">Узел</span>
					</div>
					<p class="kl-hint m-0">
						Подключение к существующему Хабу по ссылке <code class="mono">klhub://</code> с автоматическим обменом маршрутами.
					</p>
				</div>
				<button type="button" class="kl-btn w-full" onclick={openJoinHubModal}>
					Подключиться по ссылке
				</button>
			</div>
		</div>
	{:else if status.role === 'hub' && status.hub}
		{@const hub = status.hub}
		{@const onlineNodes = hub.nodes.filter((n) => n.online).length}
		{@const ascActive = Boolean(hub.wgAsc && (hub.wgAsc.jc || hub.wgAsc.s1 || hub.wgAsc.h1))}

		<div class="kl-toolbar-c kl-summary-strip">
			<div class="kl-summary-chips">
				<span class="kl-summary-chip">
					<span class="kl-status-dot up"></span>
					<span>Узлы</span>
					<strong class="tabular">{onlineNodes} / {hub.nodes.length}</strong>
				</span>
				<span class="kl-summary-chip">
					<span>Хост</span>
					<strong class="mono">{hub.externalHost}</strong>
				</span>
			</div>
		</div>

		<!-- Карточка Хаба 1-в-1 в стиле карточек серверов VK TURN -->
		<article class="kl-srv-card">
			<div class="kl-srv-top">
				<div class="kl-srv-head-title">
					<span class="kl-status-dot up" title="Хаб активен"></span>
					<h2 class="text-[15px] font-semibold m-0 truncate">{hub.name}</h2>
					<span class="kl-proto-tag">{ascActive ? 'AmneziaWG' : 'WireGuard'}</span>
				</div>

				<div class="kl-srv-inline-meta mono">
					<span title="UDP-порт WireGuard">:{hub.wgListenPort}</span>
					<span>{hub.wgIface || 'WireGuard'} ({hub.hubSubnet})</span>
					<span style="font-family: inherit;">
						{#if hub.localSubnets && hub.localSubnets.length > 0}
							LAN: {hub.localSubnets.join(', ')}
						{:else}
							Только администрирование
						{/if}
					</span>
				</div>

				<div class="kl-srv-actions">
					<button
						type="button"
						class="kl-ghost-btn"
						title="Логи Хаба"
						aria-label="Логи Хаба"
						onclick={() => void openLogsModal()}
					>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
					</button>
					<button
						type="button"
						class="kl-ghost-btn"
						title="Обновить статус"
						aria-label="Обновить статус Хаба"
						disabled={busy}
						onclick={() => void refreshSilent()}
					>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" />
						</svg>
					</button>
					<button
						type="button"
						class="kl-ghost-btn"
						title="Настройки Хаба"
						aria-label="Настройки Хаба"
						onclick={openEditHubModal}
					>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
						</svg>
					</button>
					<details class="kl-more-menu">
						<summary title="Ещё действия" aria-label="Ещё действия">
							<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor">
								<circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" />
							</svg>
						</summary>
						<div class="kl-more-menu-pop">
							<button type="button" class="kl-more-menu-item is-danger" disabled={busy} onclick={handleDeleteHub}>
								Удалить хаб
							</button>
						</div>
					</details>
				</div>
			</div>

			<!-- Аккордеон узлов (как «Пользователи» в карточке сервера VK TURN) -->
			<details class="kl-srv-details" open={hub.nodes.length > 0}>
				<summary>
					<span class="inline-flex items-center gap-2 font-semibold flex-wrap">
						<span class="kl-chev" aria-hidden="true">▸</span>
						<span>Узлы ({hub.nodes.length})</span>
						{#if onlineNodes > 0}
							<span class="kl-online-pill">
								<span class="kl-online-dot"></span>
								{onlineNodes} онлайн
							</span>
						{/if}
					</span>
					<button
						type="button"
						class="kl-btn kl-btn-sm !py-0.5 !px-2.5 text-[12px]"
						onclick={(e) => {
							e.stopPropagation();
							e.preventDefault();
							openAddNodeModal();
						}}
					>
						+ Добавить
					</button>
				</summary>

				{#if hub.nodes.length === 0}
					<div class="px-4 py-4 text-center kl-hint">
						Узлов нет. Нажмите <strong>«+ Добавить»</strong>, чтобы создать ссылку подключения.
					</div>
				{:else}
					<div>
						{#each hub.nodes as node (node.id)}
							<div class="kl-user-flat-row">
								<div class="kl-user-flat-left">
									<div class="flex items-center gap-2 min-w-0 max-w-full flex-wrap">
										<span class="kl-status-dot" class:up={node.online} title={node.online ? 'Онлайн' : 'Оффлайн'}></span>
										<strong class="truncate">{node.name}</strong>
										<code class="mono">{node.tunnelIp}</code>
										<span class="kl-badge">{profileLabels[node.profile] ?? node.profile}</span>
										{#if !node.enabled}<span class="kl-badge kl-badge-warn">Выключен</span>{/if}
									</div>
									<div class="kl-hint flex flex-wrap gap-x-3 gap-y-0.5">
										{#if node.meta?.model}
											<span>{node.meta.model} · OS {node.meta.osVersion || '?'}</span>
										{/if}
										{#if (node.rxBytes ?? 0) > 0 || (node.txBytes ?? 0) > 0}
											<span class="mono">↓ {formatBytes(node.rxBytes)} / ↑ {formatBytes(node.txBytes)}</span>
										{/if}
										{#if node.approvedSubnets && node.approvedSubnets.length > 0}
											<span>Подсети: <code class="mono">{node.approvedSubnets.join(', ')}</code></span>
										{/if}
										{#if node.virtualSubnet}
											<span>Вирт. 1:1: <code class="mono">{node.virtualSubnet}</code></span>
										{/if}
									</div>
								</div>

								<div class="flex items-center gap-1.5 flex-wrap">
									{#if node.meta?.remoteAdmin !== false}
										<a
											class="kl-btn kl-btn-sm"
											href="http://{node.tunnelIp}:{node.meta?.keenloomPort || 7780}"
											target="_blank"
											rel="noopener noreferrer"
											title="Прямой вход в KeenLoom из локальной сети Хаба"
										>
											KeenLoom ↗
										</a>
										<a
											class="kl-btn kl-btn-sm"
											href="/api/modules/hub/nodes/{encodeURIComponent(node.id)}/proxy/keenloom/"
											target="_blank"
											rel="noopener noreferrer"
											title="Открыть KeenLoom через встроенный прокси Хаба"
										>
											Прокси ↗
										</a>
										<a
											class="kl-btn kl-btn-sm"
											href="http://{node.tunnelIp}:{node.meta?.ndmsHttpPort || 80}"
											target="_blank"
											rel="noopener noreferrer"
											title="Веб-интерфейс Keenetic"
										>
											Keenetic ↗
										</a>
									{/if}
									<button type="button" class="kl-btn kl-btn-sm" onclick={() => openNodeInvite(node)}>Ссылка</button>
									<button
										type="button"
										class="kl-ghost-btn"
										title="Изменить узел"
										aria-label="Изменить {node.name}"
										onclick={() => startEditNode(node)}
									>
										<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
										</svg>
									</button>
									<button
										type="button"
										class="kl-ghost-btn is-danger"
										title="Удалить узел"
										aria-label="Удалить {node.name}"
										onclick={() => handleDeleteNode(node)}
									>
										<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<polyline points="3 6 5 6 21 6" /><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" /><path d="M10 11v6M14 11v6" />
										</svg>
									</button>
								</div>
							</div>

							{#if node.pendingSubnets && node.pendingSubnets.length > 0}
								<div class="px-4 py-2 flex flex-wrap items-center justify-between gap-2 text-sm border-t" style="background: var(--warn-soft); color: var(--warn); border-color: var(--border);">
									<span>Запрос на добавление подсетей: <code class="mono">{node.pendingSubnets.join(', ')}</code></span>
									<div class="flex gap-2">
										<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => handleApproveSubnets(node, true)}>Одобрить</button>
										<button type="button" class="kl-btn kl-btn-sm" onclick={() => handleApproveSubnets(node, false)}>Отклонить</button>
									</div>
								</div>
							{/if}
						{/each}
					</div>
				{/if}
			</details>
		</article>
	{:else if status.role === 'spoke' && status.spoke}
		{@const sp = status.spoke}
		<div class="kl-card overflow-hidden">
			<div class="px-4 py-3 flex items-center justify-between gap-3 flex-wrap border-b" style="border-color: var(--border);">
				<div class="flex items-center gap-2.5 flex-wrap">
					<span class="kl-status-dot" class:up={sp.online} class:warn={!sp.online}></span>
					<strong class="text-[15px]">Хаб «{sp.hubName}»</strong>
					<span class="kl-badge" class:kl-badge-ok={sp.online} class:kl-badge-warn={!sp.online}>
						{sp.online ? 'Онлайн' : 'Ожидание связи'}
					</span>
					<span class="kl-badge">{profileLabels[sp.profile] ?? sp.profile}</span>
				</div>
				<div class="flex items-center gap-2">
					<button
						type="button"
						class="kl-ghost-btn"
						title="Логи узла"
						aria-label="Логи узла"
						onclick={() => void openLogsModal()}
					>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
					</button>
					<button type="button" class="kl-btn kl-btn-sm" onclick={handleSpokeCheckin} disabled={busy}>Синхронизировать</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-danger" onclick={handleDisconnectSpoke} disabled={busy}>Отключиться</button>
				</div>
			</div>

			<div class="kl-specs-bar border-b" style="border-color: var(--border);">
				<div class="kl-spec-cell">
					<span class="kl-spec-k">{sp.viaExitIface ? 'Подключение (через туннель)' : 'Внешний хост Хаба'}</span>
					<span class="kl-spec-v mono">
						{#if sp.viaExitIface && sp.endpointOverride}
							{sp.endpointOverride}:{sp.port} ({sp.viaExitName || sp.viaExitIface})
						{:else}
							{sp.hubHost}:{sp.port}
						{/if}
					</span>
				</div>
				<div class="kl-spec-cell">
					<span class="kl-spec-k">IP узла</span>
					<span class="kl-spec-v mono">{sp.nodeTunIp}</span>
				</div>
				<div class="kl-spec-cell">
					<span class="kl-spec-k">Интерфейс</span>
					<span class="kl-spec-v mono">{sp.ndmsIface || '—'}</span>
				</div>
				<div class="kl-spec-cell">
					<span class="kl-spec-k">Доступные подсети</span>
					<span class="kl-spec-v mono">
						{sp.hubSubnets?.length ? sp.hubSubnets.join(', ') : 'Нет'}
					</span>
				</div>
			</div>

			{#if sp.lastError}
				<div class="px-4 py-2 text-sm border-b" style="background: var(--err-soft); color: var(--err); border-color: var(--border);">
					Ошибка синхронизации: {sp.lastError}
				</div>
			{/if}

			<form class="p-4 flex flex-col gap-3" onsubmit={handleUpdateSpoke}>
				<div class="flex flex-col gap-2">
					<div class="kl-label-row">
						<span class="kl-label">Домашние подсети этого роутера</span>
						<InfoTip text="Выбранные сегменты будут доступны со стороны Хаба." />
					</div>
					<div class="flex flex-wrap gap-2">
						{#each status.localSubnets ?? [] as sub (sub.cidr)}
							{@const isConflict = sp.hubSubnets?.includes(sub.cidr) ?? false}
							{@const mappedVirt = isConflict && Boolean(editSpokeVirtual)}
							<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
								<input
									type="checkbox"
									disabled={isConflict}
									checked={mappedVirt ? true : editSpokeSubnets.includes(sub.cidr)}
									onchange={() => (editSpokeSubnets = toggleSubnet(editSpokeSubnets, sub.cidr))}
								/>
								<span>{sub.name}</span>
								<code class="mono">{sub.cidr}</code>
								{#if mappedVirt}
									<span class="kl-badge kl-badge-ok mono">→ {editSpokeVirtual}</span>
								{:else if isConflict}
									<span class="kl-badge kl-badge-warn">Конфликт</span>
								{/if}
							</label>
						{/each}
					</div>
				</div>

				<label class="flex items-center gap-2 text-sm cursor-pointer">
					<input type="checkbox" bind:checked={editSpokeAdmin} />
					<span>Удалённое администрирование из Хаба</span>
					<InfoTip text="Открывает доступ к веб-панелям Keenetic и KeenLoom только со стороны туннеля Хаба." />
				</label>

				<div class="flex justify-end">
					<button type="submit" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy}>Сохранить</button>
				</div>
			</form>
		</div>
	{/if}
</div>

<!-- Модалка: Создать хаб -->
<dialog
	bind:this={createHubDlg}
	aria-labelledby="createHubTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(600px, calc(100vw - 24px));"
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
						В KeeneticOS не установлен компонент <strong>«WireGuard VPN»</strong>. Установите его в настройках системы Keenetic.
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
							<InfoTip text="Сегменты этого роутера, доступные узлам с режимом «Объединение подсетей»." />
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
							<InfoTip text="Если выключено, новые подсети узла потребуют ручного подтверждения на Хабе." />
						</label>
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAllowS2S} />
							<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
							<InfoTip text="Разрешает обмен трафиком между подсетями разных узлов через Хаб." />
						</label>
					</div>
				</div>
			{:else}
				<div class="kl-section">
					<div class="kl-section-head">
						<div class="kl-label-row">
							<span class="kl-section-title">Порты и подсеть (WireGuard KeeneticOS)</span>
							<InfoTip text="Используется нативный ядерный WireGuard прошивки KeeneticOS без дополнительных бинарников." />
						</div>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="createHubWGPort" class="kl-label">UDP-порт WireGuard</label>
								<InfoTip text="Подбирается автоматически среди свободных портов роутера." />
							</div>
							<input id="createHubWGPort" class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubWGPort} required />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="createHubCtrlPort" class="kl-label">Порт управления (Control API)</label>
								<InfoTip text="Внутренний HTTPS-порт, доступный только из туннеля Хаба. Используется для обмена маршрутами и статусом." />
							</div>
							<input id="createHubCtrlPort" class="kl-input mono" type="number" min="1024" max="65535" bind:value={hubCtrlPort} required />
						</div>
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="createHubSubnet" class="kl-label">Подсеть туннеля</label>
							<InfoTip text="Внутренняя подсеть Хаба: адрес .1 — Хаб, адреса .2, .3… — постоянные IP узлов." />
						</div>
						<input id="createHubSubnet" class="kl-input mono" type="text" bind:value={hubSubnet} required />
					</div>
					<label class="flex items-center gap-2 text-sm cursor-pointer pt-1">
						<input type="checkbox" bind:checked={hubEnableASC} />
						<span>Обфускация AmneziaWG (ASC)</span>
						<InfoTip text="Включает встроенную обфускацию AmneziaWG в ядерном WireGuard KeeneticOS. Параметры ASC автоматически передаются узлам в ссылке подключения." />
					</label>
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
						<InfoTip text="Скопируйте ссылку узла, созданного на главном роутере." />
					</div>
					<div class="flex flex-col sm:flex-row gap-2">
						<input
							id="inviteBox"
							class="kl-input mono flex-1"
							type="text"
							placeholder="klhub://..."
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
						<div><span class="kl-hint">IP узла:</span> <code class="mono">{decoded.invite.nodeTunIp}</code></div>
						<div class="sm:col-span-2"><span class="kl-hint">Доступ узла:</span> <strong>{profileLabels[decoded.invite.profile] ?? decoded.invite.profile}</strong></div>
					</div>

					<div class="flex flex-col gap-2 pt-2 border-t" style="border-color: var(--border);">
						<div class="kl-label-row">
							<label for="spokeRouteModeSel" class="kl-label">Способ подключения</label>
							<InfoTip text={routeModeTip} />
						</div>
						<select id="spokeRouteModeSel" class="kl-select" bind:value={spokeRouteMode}>
							<option value="direct">Напрямую</option>
							<option value="tunnel">Через туннель (VK TURN)</option>
						</select>
						{#if spokeRouteMode === 'tunnel'}
							<div class="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
								<div class="flex flex-col gap-1.5">
									<label for="spokeViaExit" class="kl-label">Клиентский туннель</label>
									{#if decoded.availableExits && decoded.availableExits.length > 0}
										<select id="spokeViaExit" class="kl-select" bind:value={spokeViaExitIface} required>
											{#each decoded.availableExits as ex (ex.ndmsIface)}
												<option value={ex.ndmsIface}>{ex.name} ({ex.ndmsIface})</option>
											{/each}
										</select>
									{:else}
										<input
											id="spokeViaExit"
											class="kl-input mono"
											type="text"
											placeholder="OpkgTun5"
											bind:value={spokeViaExitIface}
											required
										/>
									{/if}
								</div>
								<div class="flex flex-col gap-1.5">
									<div class="kl-label-row">
										<label for="spokeEpOv" class="kl-label">Внутренний IP Хаба</label>
										<InfoTip text="IP роутера-Хаба внутри выбранного туннеля (например, его Bridge0 или шлюз VK TURN)." />
									</div>
									<input
										id="spokeEpOv"
										class="kl-input mono"
										type="text"
										placeholder="192.168.10.1"
										bind:value={spokeEndpointOverride}
										required
									/>
								</div>
							</div>
						{/if}
					</div>

					{#if decoded.conflictingCidrs && decoded.conflictingCidrs.length > 0}
						<div class="text-sm px-3 py-2.5 rounded-md flex flex-col gap-2" style="background: var(--warn-soft); color: var(--warn);">
							<div>
								<strong>Совпадение подсетей:</strong> <code class="mono">{decoded.conflictingCidrs.join(', ')}</code> совпадает с подсетью Хаба.
							</div>
							{#if decoded.suggestedVirtualSubnet}
								<label class="flex items-center gap-2 text-sm cursor-pointer" style="color: var(--text);">
									<input type="checkbox" bind:checked={spokeUseVirtual} />
									<span>Включить виртуальную подсеть 1:1 (<code class="mono">{spokeVirtualSubnet}</code>)</span>
								</label>
								<span class="kl-hint">
									Устройства этого роутера будут доступны со стороны Хаба по адресам <code class="mono">{spokeVirtualSubnet.replace(/\.0\/\d+$/, '.X')}</code> (последний октет совпадает).
								</span>
							{/if}
						</div>
					{/if}

					<div class="flex flex-col gap-2">
						<div class="kl-label-row">
							<span class="kl-label">Домашние подсети этого роутера</span>
							<InfoTip text="Выбранные подсети будут автоматически переданы Хабу после подключения." />
						</div>
						<div class="flex flex-wrap gap-2">
							{#each decoded.localSubnets ?? [] as sub (sub.cidr)}
								{@const isConflict = decoded.conflictingCidrs?.includes(sub.cidr) ?? false}
								{@const mappedVirt = isConflict && spokeUseVirtual && spokeVirtualSubnet}
								<label class="flex items-center gap-2 text-sm px-3 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border);">
									<input
										type="checkbox"
										disabled={isConflict}
										checked={mappedVirt ? true : spokeSelectedSubnets.includes(sub.cidr)}
										onchange={() => (spokeSelectedSubnets = toggleSubnet(spokeSelectedSubnets, sub.cidr))}
									/>
									<span>{sub.name}</span>
									<code class="mono">{sub.cidr}</code>
									{#if mappedVirt}
										<span class="kl-badge kl-badge-ok mono">→ {spokeVirtualSubnet}</span>
									{:else if isConflict}
										<span class="kl-badge kl-badge-warn">Конфликт</span>
									{/if}
								</label>
							{/each}
						</div>
					</div>

					<label class="flex items-center gap-2 text-sm cursor-pointer">
						<input type="checkbox" bind:checked={spokeAllowAdmin} />
						<span>Удалённое администрирование из Хаба</span>
						<InfoTip text="Открывает доступ к веб-панелям Keenetic и KeenLoom этого роутера со стороны Хаба." />
					</label>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(joinHubDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy || !decoded}>
				{busy ? 'Подключение…' : 'Подключиться'}
			</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Настройки Хаба -->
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
							<InfoTip text="Если выключено, новые подсети узла потребуют ручного подтверждения на Хабе." />
						</label>
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubAllowS2S} />
							<span>Маршрутизация между узлами (Spoke-to-Spoke)</span>
							<InfoTip text="Разрешает обмен трафиком между подсетями разных узлов через Хаб." />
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
						<label class="flex items-center gap-2 text-sm cursor-pointer">
							<input type="checkbox" bind:checked={hubEnableASC} />
							<span>Обфускация AmneziaWG (ASC)</span>
							<InfoTip text="При смене этого флага переподключите узлы по обновлённой ссылке (параметры ASC должны совпадать с обеих сторон)." />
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
					<input class="kl-input" type="text" placeholder="Роутер-2" bind:value={newNodeName} required />
				</label>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="newNodeProf" class="kl-label">Доступ узла</label>
						<InfoTip text={profileTip} />
					</div>
					<select id="newNodeProf" class="kl-select" bind:value={newNodeProfile}>
						<option value="admin_only">Только администрирование</option>
						<option value="hub_to_spoke">Хаб → Узел (односторонний)</option>
						<option value="bidirectional">Объединение подсетей</option>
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
						<InfoTip text={profileTip} />
					</div>
					<select id="editNodeProf" class="kl-select" bind:value={editNodeProfile}>
						<option value="admin_only">Только администрирование</option>
						<option value="hub_to_spoke">Хаб → Узел (односторонний)</option>
						<option value="bidirectional">Объединение подсетей</option>
					</select>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editNodeVS" class="kl-label">Виртуальная подсеть 1:1 (опционально)</label>
						<InfoTip text="Трансляция префикса при совпадении локальных подсетей (например 192.168.1.0/24): последний октет устройств сохраняется 1-в-1." />
					</div>
					<input id="editNodeVS" class="kl-input mono" type="text" placeholder="10.100.2.0/24" bind:value={editNodeVirtualSubnet} />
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
			Вставьте эту ссылку на удалённом роутере в разделе <strong>«Хаб → Подключиться к хабу»</strong>:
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

<!-- Единая модалка живого лога (как в VK TURN) -->
<dialog
	bind:this={logDlg}
	onclose={stopLogPolling}
	aria-labelledby="hubLogTitle"
	class="kl-dialog"
	style="width: min(680px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, logDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2.5 min-w-0">
			<span
				class="kl-status-dot"
				class:up={status?.role === 'hub' || Boolean(status?.spoke?.online)}
				class:err={Boolean(status?.spoke?.lastError)}
			></span>
			<h2 id="hubLogTitle" class="text-[16px] font-bold m-0 truncate">
				Живой лог: {status?.hub?.name || status?.spoke?.hubName || 'Хаб'}
			</h2>
		</div>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(logDlg)}>✕</button>
	</div>
	<div class="p-0">
		<pre
			bind:this={logPreEl}
			class="mono text-[13px] leading-relaxed p-4 overflow-auto max-h-[380px] m-0 whitespace-pre-wrap break-all"
			style="background: var(--bg-code); color: var(--text-muted);"
		>{logLines.length ? logLines.join('\n') : (logLoading ? 'Загрузка логов…' : 'Лог пока пуст.')}</pre>
	</div>
	<div class="px-5 py-3 border-t flex items-center justify-between gap-2" style="background: var(--surface-2); border-color: var(--border);">
		<div class="flex items-center gap-2">
			<button type="button" class="kl-btn kl-btn-sm" disabled={logLoading} onclick={() => void refreshLogs()}>Обновить</button>
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => (logLines = [])}>Очистить</button>
			<button type="button" class="kl-btn kl-btn-sm" disabled={logLines.length === 0} onclick={() => copyText(logLines.join('\n'))}>Копировать</button>
		</div>
		<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={() => closeDialog(logDlg)}>Закрыть</button>
	</div>
</dialog>
