<script lang="ts">
	import { onMount } from 'svelte';
	import {
		api,
		APIError,
		type ExitDescriptor,
		type HubDecodedInvite,
		type HubNodeView,
		type HubWGASC
	} from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { copyText as copyToClipboard } from '$lib/clipboard';
	import { hubStore } from '$lib/hub.svelte';
	import InfoTip from '$lib/components/InfoTip.svelte';

	let busy = $state(false);
	let detectingHost = $state(false);
	let nodesExpanded = $state(false);
	let peersExpanded = $state(false);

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
	let editSpokeDlg = $state<HTMLDialogElement | undefined>(undefined);
	let inviteDlg = $state<HTMLDialogElement | undefined>(undefined);
	let logDlg = $state<HTMLDialogElement | undefined>(undefined);
	let logPreEl = $state<HTMLPreElement | undefined>(undefined);

	let logLines = $state<string[]>([]);
	let logLoading = $state(false);
	let logOpen = $state(false);
	let logTimer: ReturnType<typeof setInterval> | null = null;

	// Табы модалок создания и редактирования Хаба / Узла
	let createTab = $state<'main' | 'net'>('main');
	let editTab = $state<'main' | 'net'>('main');
	let editSpokeTab = $state<'main' | 'conn'>('main');
	let joinStep = $state<1 | 2>(1);
	let joinTab = $state<'main' | 'net'>('main');

	// Форма создания / редактирования Хаба
	let hubName = $state('server-hub');
	let hubHost = $state('');
	let hubSubnet = $state('10.100.0.1/24');
	let hubWGPort = $state(51820);
	let hubEnableASC = $state(true);
	let hubDraftASC = $state<HubWGASC | null>(null);
	let hubStageTransport = $state(true);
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
	let editNodeVirtualSubnet = $state('');

	// Редактирование Узла (Spoke)
	let editSpokeSubnets = $state<string[]>([]);
	let editSpokeAdmin = $state(true);
	let editSpokeUseVirtual = $state(false);
	let editSpokeVirtual = $state('');
	let editSpokeRouteMode = $state<'direct' | 'tunnel'>('direct');
	let editSpokeViaExit = $state('');
	let editSpokeEndpointOverride = $state('');
	let editSpokeInvite = $state('');
	let spokeExits = $state<ExitDescriptor[]>([]);

	let editHubTransportChanged = $derived.by(() => {
		const h = status?.hub;
		if (!h || !h.wgEnabled) return false;
		const curAsc = Boolean(h.wgAscEnabled ?? (h.wgAsc && (h.wgAsc.jc || h.wgAsc.s1 || h.wgAsc.h1)));
		return Number(hubWGPort) !== (h.wgListenPort ?? 51820) || hubEnableASC !== curAsc || (hubEnableASC && hubDraftASC !== null);
	});

	function randIntRange(min: number, max: number): number {
		const span = max - min + 1;
		const buf = new Uint32Array(1);
		crypto.getRandomValues(buf);
		return min + (buf[0] % span);
	}

	function generateClientASC(): HubWGASC {
		const jc = randIntRange(3, 6);
		const jmin = randIntRange(40, 55);
		const jmax = randIntRange(70, 110);
		const s1 = randIntRange(15, 120);
		let s2 = randIntRange(15, 120);
		while (s1 + 56 === s2) {
			s2 = randIntRange(15, 120);
		}
		const used = new Set<number>();
		const nextH = () => {
			let h = randIntRange(5, 2147483647);
			while (used.has(h)) h = randIntRange(5, 2147483647);
			used.add(h);
			return h;
		};
		return { jc, jmin, jmax, s1, s2, h1: nextH(), h2: nextH(), h3: nextH(), h4: nextH() };
	}

	function updateDraftASCField(field: keyof HubWGASC, rawVal: string) {
		const base = hubDraftASC ?? status?.hub?.wgSavedAsc ?? status?.hub?.wgAsc ?? generateClientASC();
		const num = Number.parseInt(rawVal, 10);
		hubDraftASC = { ...base, [field]: Number.isFinite(num) ? num : 0 };
	}

	function validateASC(a: HubWGASC): string | null {
		const jc = a.jc ?? -1;
		const jmin = a.jmin ?? -1;
		const jmax = a.jmax ?? -1;
		const s1 = a.s1 ?? -1;
		const s2 = a.s2 ?? -1;
		const hs = [a.h1 ?? -1, a.h2 ?? -1, a.h3 ?? -1, a.h4 ?? -1];
		if (!Number.isInteger(jc) || jc < 1 || jc > 128) return 'ASC: Jc должен быть от 1 до 128';
		if (!Number.isInteger(jmin) || jmin < 1 || !Number.isInteger(jmax) || jmax < jmin || jmax > 1280) {
			return 'ASC: Jmin должен быть ≥ 1, Jmax ≥ Jmin (до 1280)';
		}
		if (!Number.isInteger(s1) || s1 < 0 || !Number.isInteger(s2) || s2 < 0 || s1 + 56 === s2) {
			return 'ASC: S1 и S2 должны быть ≥ 0 и S1 + 56 ≠ S2';
		}
		if (hs.some((h) => !Number.isInteger(h) || h < 5 || h > 2147483647)) {
			return 'ASC: H1..H4 должны быть целыми числами от 5 до 2147483647';
		}
		if (new Set(hs).size !== 4) {
			return 'ASC: H1, H2, H3 и H4 должны быть уникальными';
		}
		return null;
	}

	function formatSubnetBadge(cidr: string, names?: Record<string, string>): string {
		const br = names?.[cidr];
		return br ? `${br} · ${cidr}` : cidr;
	}

	function localBridgeName(cidr: string): string {
		const found = status?.localSubnets?.find((s) => s.cidr === cidr);
		return found?.name || '';
	}

	function conflictLocalBridge(hubSubnets: string[]): string {
		const found = status?.localSubnets?.find((s) => hubSubnets.includes(s.cidr));
		return found?.name || 'Bridge0';
	}

	function stripMask(cidr: string): string {
		return cidr.split('/')[0] || cidr;
	}

	const profileLabels: Record<string, string> = {
		admin_only: 'Только управление',
		hub_to_spoke: 'Только к узлу',
		bidirectional: 'Обмен сетями'
	};

	async function copyInline(val: string) {
		if (!val) return;
		const ok = await copyToClipboard(val);
		if (ok) app.notifySuccess(`Скопировано: ${val}`);
	}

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
		hubDraftASC = null;
		hubStageTransport = true;
		openDialog(editHubDlg);
		if (!hostInfo) void detectExternalHost(true);
	}

	function openJoinHubModal() {
		decoded = null;
		joinStep = 1;
		joinTab = 'main';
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
		if (hubEnableASC && hubDraftASC) {
			const ascErr = validateASC(hubDraftASC);
			if (ascErr) {
				app.notifyError(ascErr);
				return;
			}
		}
		const hasNodes = (status?.hub?.nodes.length ?? 0) > 0;
		const useStaged = editHubTransportChanged && hasNodes && hubStageTransport;
		if (editHubTransportChanged && hasNodes && !hubStageTransport) {
			if (!confirm('Смена режима WG/AWG или порта сразу разорвёт связь с подключёнными узлами — на каждом узле потребуется обновить ссылку klhub://. Продолжить?')) {
				return;
			}
		}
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
				enableAsc: hubEnableASC,
				...(hubEnableASC && hubDraftASC ? { wgAsc: hubDraftASC } : {}),
				stageTransport: useStaged
			});
			hubStore.setStatus(next);
			syncFormFromStore();
			closeDialog(editHubDlg);
			app.notifySuccess(
				useStaged
					? 'Переход транспорта подготовлен — дождитесь синхронизации узлов и нажмите «Применить переход»'
					: 'Настройки Хаба обновлены'
			);
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleApplyPendingTransport() {
		const hub = status?.hub;
		if (!hub?.pendingTransport) return;
		const ready = hub.nodes.filter((n) => n.transportReady).length;
		const total = hub.nodes.length;
		if (ready < total) {
			if (!confirm(`К переходу готовы ${ready} из ${total} узлов. Несинхронизированные узлы потребуют обновления ссылки klhub:// вручную. Применить переход сейчас?`)) {
				return;
			}
		}
		busy = true;
		try {
			const next = await api.hubApplyPendingTransport();
			hubStore.setStatus(next);
			syncFormFromStore();
			app.notifySuccess('Переход транспорта Хаба применён — готовые узлы переподключатся автоматически');
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleCancelPendingTransport() {
		busy = true;
		try {
			const next = await api.hubCancelPendingTransport();
			hubStore.setStatus(next);
			syncFormFromStore();
			app.notify('Подготовленный переход транспорта отменён');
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
			joinTab = 'main';
			joinStep = 2;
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

	async function openEditSpokeModal() {
		const sp = status?.spoke;
		if (!sp) return;
		editSpokeTab = 'main';
		editSpokeSubnets = [...(sp.localSubnets ?? [])];
		editSpokeAdmin = sp.allowRemoteAdmin;
		editSpokeVirtual = sp.virtualSubnet || '';
		editSpokeUseVirtual = Boolean(sp.virtualSubnet);
		editSpokeRouteMode = sp.viaExitIface ? 'tunnel' : 'direct';
		editSpokeViaExit = sp.viaExitIface || '';
		editSpokeEndpointOverride = sp.endpointOverride || '';
		editSpokeInvite = '';
		openDialog(editSpokeDlg);
		const cached = app.systemInfo?.exits ?? [];
		if (cached.length > 0) {
			spokeExits = cached.filter((x) => x.ndmsIface);
		} else {
			try {
				const info = await api.systemInfo();
				spokeExits = (info.exits ?? []).filter((x) => x.ndmsIface);
			} catch {
				// ignore exits fetch error
			}
		}
		if (editSpokeRouteMode === 'tunnel' && !editSpokeViaExit && spokeExits.length > 0) {
			editSpokeViaExit = spokeExits[0].ndmsIface;
		}
	}

	async function handleToggleNodeEnabled(node: HubNodeView) {
		busy = true;
		try {
			await api.hubUpdateNode(node.id, { enabled: !node.enabled });
			app.notify(node.enabled ? `Узел «${node.name}» выключен` : `Узел «${node.name}» включён`);
			await refreshSilent(false);
		} catch (err) {
			app.notifyError(errMsg(err));
		} finally {
			busy = false;
		}
	}

	async function handleToggleSpoke(nextEnabled: boolean) {
		busy = true;
		try {
			const next = await api.hubToggleSpoke(nextEnabled);
			hubStore.setStatus(next);
			app.notify(nextEnabled ? 'Подключение к Хабу включено' : 'Подключение к Хабу приостановлено');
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
			const selectedExit = spokeExits.find((x) => x.ndmsIface === editSpokeViaExit);
			const next = await api.hubUpdateSpoke({
				...(editSpokeInvite.trim() ? { invite: editSpokeInvite.trim() } : {}),
				localSubnets: editSpokeSubnets,
				hasLocalSubnets: true,
				allowRemoteAdmin: editSpokeAdmin,
				virtualSubnet: editSpokeUseVirtual ? editSpokeVirtual.trim() : '',
				viaExitIface: editSpokeRouteMode === 'tunnel' ? editSpokeViaExit : '',
				viaExitName: editSpokeRouteMode === 'tunnel' ? (selectedExit?.name ?? '') : '',
				endpointOverride: editSpokeRouteMode === 'tunnel' ? editSpokeEndpointOverride.trim() : ''
			});
			hubStore.setStatus(next);
			syncFormFromStore();
			closeDialog(editSpokeDlg);
			app.notifySuccess(editSpokeInvite.trim() ? 'Подключение и настройки узла обновлены' : 'Настройки узла обновлены');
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

<div class="flex flex-col gap-4">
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
					<span class="kl-status-dot" class:up={onlineNodes > 0}></span>
					<span>В сети</span>
					<strong class="tabular">{onlineNodes} из {hub.nodes.length}</strong>
				</span>
				<span class="kl-summary-chip">
					<span>Внешний хост</span>
					<button type="button" class="kl-copy-inline kl-sensitive-host font-semibold" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(hub.externalHost)}>
						{hub.externalHost}
					</button>
				</span>
				<span class="kl-summary-chip">
					<span>IP хаба</span>
					<button type="button" class="kl-copy-inline font-semibold" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(stripMask(hub.hubSubnet))}>
						{stripMask(hub.hubSubnet)}
					</button>
				</span>
				<span class="kl-summary-chip">
					<span>Протокол</span>
					<strong class="tabular">{ascActive ? 'AWG' : 'WG'} · :{hub.wgListenPort}</strong>
				</span>
			</div>
			<button type="button" class="kl-btn kl-btn-primary" onclick={openAddNodeModal}>
				+ Добавить узел
			</button>
		</div>

		<article class="kl-card">
			<div class="px-4 py-3 flex flex-col md:flex-row md:items-center justify-between gap-2.5 md:gap-4">
				<div class="space-y-1 min-w-0">
					<div class="flex flex-wrap items-center gap-2">
						<span class="kl-status-dot up" title="Хаб активен"></span>
						<h2 class="text-[15px] font-semibold m-0 truncate">{hub.name}</h2>
						<span class="kl-badge kl-badge-ok">Активен</span>
					</div>
					<div class="pl-4 flex flex-col md:flex-row md:flex-wrap md:items-center gap-y-0.5 gap-x-2 text-[12px]" style="color: var(--text-faint);">
						<span>
							Домашняя сеть:
							{#if (hub.localSubnets ?? []).length > 0}
								{#each hub.localSubnets ?? [] as hs, i (hs)}
									{#if i > 0}, {/if}
									<button type="button" class="kl-copy-inline font-medium" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(hs)}>{hs}</button>
								{/each}
							{:else}
								<span style="color: var(--text-muted);">не выбрана</span>
							{/if}
						</span>
						<span class="kl-hub-only-desktop" aria-hidden="true">·</span>
						<span>Общение узлов ({hub.allowSpokeToSpoke ? 'вкл' : 'выкл'})</span>
					</div>
				</div>

				<!-- Desktop header actions -->
				<div class="kl-hub-only-desktop flex items-center gap-0.5 shrink-0">
					<button type="button" class="kl-icon-btn" title="Логи Хаба" aria-label="Логи Хаба" onclick={() => void openLogsModal()}>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
					</button>
					<button type="button" class="kl-icon-btn" title="Обновить статус" aria-label="Обновить статус Хаба" disabled={busy} onclick={() => void refreshSilent(false)}>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" />
						</svg>
					</button>
					<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Настройки Хаба" onclick={openEditHubModal}>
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
							<button type="button" class="kl-more-menu-item is-danger" disabled={busy} onclick={handleDeleteHub}>Удалить хаб</button>
						</div>
					</details>
				</div>

				<!-- Mobile header actions -->
				<div class="kl-hub-only-mobile kl-mob-actions">
					<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => void openLogsModal()}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
						Лог
					</button>
					<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={openEditHubModal}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
						</svg>
						Изменить
					</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only" title="Обновить" disabled={busy} onclick={() => void refreshSilent(false)}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" />
						</svg>
					</button>
					<details class="kl-more-menu">
						<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Ещё">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
								<circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" />
							</svg>
						</summary>
						<div class="kl-more-menu-pop">
							<button type="button" class="kl-more-menu-item is-danger" disabled={busy} onclick={handleDeleteHub}>Удалить хаб</button>
						</div>
					</details>
				</div>
			</div>

			{#if hub.pendingTransport}
				{@const pt = hub.pendingTransport}
				{@const readyNodes = hub.nodes.filter((n) => n.transportReady).length}
				<div class="px-4 py-3 border-t flex flex-wrap items-center justify-between gap-3" style="border-color: var(--border); background: var(--bg-subpanel);">
					<div class="flex flex-col gap-0.5 text-[13px] min-w-0">
						<div class="font-semibold flex items-center gap-2 flex-wrap">
							<span>Подготовлен переход транспорта:</span>
							<span class="kl-proto-tag">{pt.ascEnabled ? 'AmneziaWG' : 'WireGuard'}</span>
							<span class="tabular">:{pt.listenPort}</span>
							<span class="kl-badge {readyNodes === hub.nodes.length ? 'kl-badge-ok' : 'kl-badge-warn'}">
								Готово узлов: {readyNodes} / {hub.nodes.length}
							</span>
						</div>
						<div class="text-[12px]" style="color: var(--text-muted);">
							Онлайн-узлы получают новые параметры через check-in. После нажатия «Применить переход» они переподключатся автоматически.
						</div>
					</div>
					<div class="flex items-center gap-2 shrink-0">
						<button type="button" class="kl-btn kl-btn-sm" disabled={busy} onclick={handleCancelPendingTransport}>Отменить</button>
						<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" disabled={busy} onclick={handleApplyPendingTransport}>Применить переход</button>
					</div>
				</div>
			{/if}

			<button type="button" class="kl-acc-bar" onclick={() => (nodesExpanded = !nodesExpanded)}>
				<span class="inline-flex items-center gap-2 font-medium">
					<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="transform: rotate({nodesExpanded ? '0' : '-90'}deg); transition: transform 150ms">
						<polyline points="6 9 12 15 18 9" />
					</svg>
					<span>Узлы ({hub.nodes.length})</span>
					{#if onlineNodes > 0}
						<span style="color: var(--ok);">· {onlineNodes} в сети</span>
					{/if}
				</span>
				<span style="color: var(--text-faint);">{nodesExpanded ? 'Свернуть' : 'Развернуть'}</span>
			</button>

			{#if nodesExpanded}
				{#if hub.nodes.length === 0}
					<div class="px-4 py-4 text-center kl-hint border-t" style="border-color: var(--border);">
						Узлов нет. Нажмите <strong>«+ Добавить узел»</strong>, чтобы создать ссылку подключения.
					</div>
				{:else}
					<div class="kl-col-head-bar kl-cols-hub-nodes">
						<div>Устройство</div>
						<div>Режим доступа</div>
						<div>Доступные сети</div>
						<div>Трафик</div>
						<div class="text-right">Управление</div>
					</div>

					{#each hub.nodes as node (node.id)}
						{@const origConflict = (hub.localSubnets ?? [])[0] || node.virtualSourceBridge || 'Лок. сеть'}
						{@const hasSubnets = Boolean(node.virtualSubnet || (node.approvedSubnets && node.approvedSubnets.length > 0))}
						{@const hasTraffic = (node.rxBytes ?? 0) > 0 || (node.txBytes ?? 0) > 0}

						<!-- Desktop row -->
						<div class="kl-entity-row kl-cols-hub-nodes kl-hub-only-desktop">
							<div class="space-y-0.5 min-w-0">
								<div class="flex items-center gap-2">
									<span class="kl-status-dot" class:up={node.online} title={node.online ? 'В сети' : 'Не в сети'}></span>
									<strong class="text-[14px] font-semibold truncate">{node.name}</strong>
									{#if hub.pendingTransport}
										<span class="kl-badge {node.transportReady ? 'kl-badge-ok' : 'kl-badge-warn'}">
											{node.transportReady ? '✓ Готов' : 'Sync'}
										</span>
									{/if}
								</div>
								<div class="pl-4 text-[12px]">
									<button type="button" class="kl-copy-inline" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(node.tunnelIp)}>
										{node.tunnelIp}
									</button>
								</div>
							</div>

							<div>
								<span class="kl-badge">{profileLabels[node.profile] ?? node.profile}</span>
							</div>

							<div>
								{#if !hasSubnets}
									<span class="text-[12px]" style="color: var(--text-faint);">—</span>
								{:else}
									<div class="kl-subnet-grid">
										{#if node.virtualSubnet}
											<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(origConflict)}>{origConflict}</button>
											<span class="text-center" style="color: var(--text-faint);">→</span>
											<span>
												<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(node.virtualSubnet ?? '')}>{node.virtualSubnet}</button>
												<span style="color: var(--text-faint);"> вирт.</span>
											</span>
										{/if}
										{#each node.approvedSubnets ?? [] as sub (sub)}
											<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(sub)}>{sub}</button>
											<span></span>
											<span></span>
										{/each}
									</div>
								{/if}
							</div>

							<div class="text-[12px] tabular">
								{#if hasTraffic}
									<span style="color: var(--text-muted);">↓ {formatBytes(node.rxBytes)} · ↑ {formatBytes(node.txBytes)}</span>
								{:else}
									<span style="color: var(--text-faint);">—</span>
								{/if}
							</div>

							<div class="flex items-center gap-1 justify-end">
								{#if node.online && node.meta?.remoteAdmin !== false}
									<a class="kl-btn kl-btn-sm" href="http://{node.tunnelIp}:{node.meta?.keenloomPort || 7780}" target="_blank" rel="noopener noreferrer" title="Открыть keenloom">keenloom ↗</a>
									<a class="kl-btn kl-btn-sm" href="http://{node.tunnelIp}:{node.meta?.ndmsHttpPort || 80}" target="_blank" rel="noopener noreferrer" title="Открыть веб-интерфейс Keenetic">Keenetic ↗</a>
								{/if}
								<button type="button" class="kl-icon-btn" title="Ссылка-приглашение" aria-label="Ссылка подключения {node.name}" onclick={() => openNodeInvite(node)}>
									<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
										<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
										<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
									</svg>
								</button>
								<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Изменить {node.name}" onclick={() => startEditNode(node)}>
									<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
										<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
									</svg>
								</button>
								<details class="kl-more-menu">
									<summary title="Ещё действия" aria-label="Ещё действия для {node.name}">
										<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor">
											<circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" />
										</svg>
									</summary>
									<div class="kl-more-menu-pop">
										<button type="button" class="kl-more-menu-item is-danger" onclick={() => handleDeleteNode(node)}>Удалить узел</button>
									</div>
								</details>
								<input type="checkbox" switch class="ml-1" checked={node.enabled} disabled={busy} title={node.enabled ? `Выключить ${node.name}` : `Включить ${node.name}`} aria-label="Переключить узел {node.name}" onchange={() => void handleToggleNodeEnabled(node)} />
							</div>
						</div>

						<!-- Mobile row (inside Hub card) -->
						<div class="px-4 py-3 space-y-2 border-t kl-hub-only-mobile" style="border-color: var(--border);">
							<div class="flex items-start justify-between gap-2">
								<div class="space-y-0.5 min-w-0">
									<div class="flex items-center gap-2">
										<span class="kl-status-dot" class:up={node.online}></span>
										<strong class="text-[14px] font-semibold truncate">{node.name}</strong>
										<span class="text-[12px]" style="color: {node.online ? 'var(--ok)' : 'var(--text-faint)'};">{node.online ? 'В сети' : 'Не в сети'}</span>
									</div>
									<div class="pl-4 text-[12px] flex flex-wrap items-center gap-x-2 gap-y-0.5">
										<button type="button" class="kl-copy-inline" onclick={() => void copyInline(node.tunnelIp)}>{node.tunnelIp}</button>
										<span style="color: var(--text-faint);">·</span>
										<span style="color: var(--text-muted);">{profileLabels[node.profile] ?? node.profile}</span>
									</div>
								</div>
								<input type="checkbox" switch checked={node.enabled} disabled={busy} aria-label="Переключить узел {node.name}" onchange={() => void handleToggleNodeEnabled(node)} />
							</div>

							{#if hasSubnets || hasTraffic}
								<div class="pt-2 pl-4 space-y-1 text-[12px] border-t" style="border-color: var(--border);">
									{#if hasSubnets}
										<div class="kl-subnet-grid">
											{#if node.virtualSubnet}
												<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(origConflict)}>{origConflict}</button>
												<span class="text-center" style="color: var(--text-faint);">→</span>
												<span>
													<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(node.virtualSubnet ?? '')}>{node.virtualSubnet}</button>
													<span style="color: var(--text-faint);"> вирт.</span>
												</span>
											{/if}
											{#each node.approvedSubnets ?? [] as sub (sub)}
												<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(sub)}>{sub}</button>
												<span></span>
												<span></span>
											{/each}
										</div>
									{/if}
									{#if hasTraffic}
										<div class="tabular" style="color: var(--text-muted);">Трафик: ↓ {formatBytes(node.rxBytes)} · ↑ {formatBytes(node.txBytes)}</div>
									{/if}
								</div>
							{/if}

							<div class="kl-mob-actions">
								{#if node.online && node.meta?.remoteAdmin !== false}
									<a class="kl-btn kl-btn-sm flex-1" href="http://{node.tunnelIp}:{node.meta?.keenloomPort || 7780}" target="_blank" rel="noopener noreferrer">keenloom ↗</a>
									<a class="kl-btn kl-btn-sm flex-1" href="http://{node.tunnelIp}:{node.meta?.ndmsHttpPort || 80}" target="_blank" rel="noopener noreferrer">Keenetic ↗</a>
									<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only" title="Ссылка-приглашение" onclick={() => openNodeInvite(node)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
											<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
										</svg>
									</button>
									<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only" title="Изменить" onclick={() => startEditNode(node)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
										</svg>
									</button>
								{:else}
									<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openNodeInvite(node)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
											<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
										</svg>
										Ссылка
									</button>
									<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => startEditNode(node)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
											<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
										</svg>
										Изменить
									</button>
								{/if}
								<details class="kl-more-menu">
									<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Удалить узел">
										<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
											<circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" />
										</svg>
									</summary>
									<div class="kl-more-menu-pop">
										<button type="button" class="kl-more-menu-item is-danger" onclick={() => handleDeleteNode(node)}>Удалить узел</button>
									</div>
								</details>
							</div>
						</div>

						{#if node.pendingSubnets && node.pendingSubnets.length > 0}
							<div class="px-4 py-2 flex flex-wrap items-center justify-between gap-2 text-sm border-t" style="background: var(--warn-soft); color: var(--warn); border-color: var(--border);">
								<span>Запрос на добавление подсетей: <span class="tabular">{node.pendingSubnets.join(', ')}</span></span>
								<div class="flex gap-2">
									<button type="button" class="kl-btn kl-btn-sm kl-btn-primary" onclick={() => handleApproveSubnets(node, true)}>Одобрить</button>
									<button type="button" class="kl-btn kl-btn-sm" onclick={() => handleApproveSubnets(node, false)}>Отклонить</button>
								</div>
							</div>
						{/if}
					{/each}
				{/if}
			{/if}
		</article>
	{:else if status.role === 'spoke' && status.spoke}
		{@const sp = status.spoke}
		{@const spAscActive = Boolean(sp.asc && (sp.asc.jc || sp.asc.s1 || sp.asc.h1))}
		{@const remotePeers = sp.allowSpokeToSpoke ? (sp.remotePeers ?? []) : []}
		{@const availCount = 1 + remotePeers.length}
		{@const onlineAvailCount = (sp.online ? 1 : 0) + remotePeers.filter((p) => sp.online && p.online).length}
		{@const conflictBr = conflictLocalBridge(sp.hubSubnets ?? [])}

		{@const spokeEndpoint = sp.viaExitIface && sp.endpointOverride ? `${sp.endpointOverride}:${sp.port}` : `${sp.hubHost}:${sp.port}`}
		{@const spokeTransport = `${sp.viaExitIface ? `Через ${sp.viaExitName || sp.viaExitIface}` : 'Напрямую'} · ${spAscActive ? 'AWG' : 'WG'}`}

		<div class="kl-toolbar-c kl-summary-strip">
			<div class="kl-summary-chips">
				<span class="kl-summary-chip">
					<span class="kl-status-dot" class:up={sp.enabled && sp.online} class:warn={sp.enabled && !sp.online}></span>
					<span>Подключение</span>
					<strong>{!sp.enabled ? 'Выключен' : sp.online ? 'В сети' : 'Ожидание связи'}</strong>
				</span>
				<span class="kl-summary-chip">
					<span>Мой IP в хабе</span>
					<button type="button" class="kl-copy-inline font-semibold" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(stripMask(sp.nodeTunIp))}>
						{stripMask(sp.nodeTunIp)}
					</button>
				</span>
				<span class="kl-summary-chip">
					<span>Адрес хаба</span>
					<button type="button" class="kl-copy-inline kl-sensitive-host font-semibold" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(spokeEndpoint)}>
						{spokeEndpoint}
					</button>
				</span>
				<span class="kl-summary-chip">
					<span>Способ</span>
					<strong>{spokeTransport}</strong>
				</span>
			</div>
		</div>

		<article class="kl-card">
			<div class="px-4 py-3 flex flex-col md:flex-row md:items-center justify-between gap-2.5 md:gap-4">
				<div class="space-y-1 min-w-0">
					<div class="flex items-center justify-between gap-2">
						<div class="flex flex-wrap items-center gap-2 min-w-0">
							<span class="kl-status-dot" class:up={sp.enabled && sp.online} class:warn={sp.enabled && !sp.online}></span>
							<h2 class="text-[15px] font-semibold m-0 truncate">{sp.hubName}</h2>
							{#if !sp.enabled}
								<span class="kl-badge kl-badge-warn">Выключен</span>
							{:else if sp.online}
								<span class="kl-badge kl-badge-ok">Подключено</span>
							{:else}
								<span class="kl-badge kl-badge-warn">Ожидание</span>
							{/if}
						</div>
						<input
							type="checkbox"
							switch
							class="kl-hub-only-mobile"
							checked={sp.enabled}
							disabled={busy}
							aria-label="Переключить подключение к Хабу"
							onchange={() => void handleToggleSpoke(!sp.enabled)}
						/>
					</div>

					<div class="pl-4 flex flex-col md:flex-row md:flex-wrap md:items-center gap-y-0.5 gap-x-2 text-[12px]" style="color: var(--text-faint);">
						<span>
							Отдаём сети:
							{#if (sp.localSubnets ?? []).length > 0}
								{#each sp.localSubnets ?? [] as ls, i (ls)}
									{@const isConf = Boolean(conflictBr && sp.virtualSubnet && localBridgeName(ls) === conflictBr)}
									{#if i > 0}, {/if}
									<button
										type="button"
										class="kl-copy-inline font-medium"
										title={isConf ? `В хабе доступна как ${sp.virtualSubnet}` : 'Нажмите, чтобы скопировать'}
										onclick={() => void copyInline(ls)}
									>
										{ls}
									</button>
								{/each}
							{:else}
								<span style="color: var(--text-muted);">не открыты</span>
							{/if}
						</span>
						<span class="kl-hub-only-desktop" aria-hidden="true">·</span>
						<span>Удалённое управление ({sp.allowRemoteAdmin ? 'вкл' : 'выкл'})</span>
					</div>
				</div>

				<!-- Desktop header actions -->
				<div class="kl-hub-only-desktop flex items-center gap-0.5 shrink-0">
					<button type="button" class="kl-icon-btn" title="Живой лог" aria-label="Живой лог" onclick={() => void openLogsModal()}>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
					</button>
					<button type="button" class="kl-icon-btn" title="Синхронизировать с Хабом" aria-label="Синхронизировать с Хабом" disabled={busy || !sp.enabled} onclick={handleSpokeCheckin}>
						<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" />
						</svg>
					</button>
					<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Настройки подключения" onclick={() => void openEditSpokeModal()}>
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
							<button type="button" class="kl-more-menu-item is-danger" disabled={busy} onclick={handleDisconnectSpoke}>Удалить подключение</button>
						</div>
					</details>
					<input
						type="checkbox"
						switch
						class="ml-1.5"
						checked={sp.enabled}
						disabled={busy}
						title={sp.enabled ? 'Приостановить туннель (без удаления настроек)' : 'Включить туннель'}
						aria-label="Переключить подключение к Хабу"
						onchange={() => void handleToggleSpoke(!sp.enabled)}
					/>
				</div>

				<!-- Mobile header actions -->
				<div class="kl-hub-only-mobile kl-mob-actions">
					<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => void openLogsModal()}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" />
						</svg>
						Лог
					</button>
					<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => void openEditSpokeModal()}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
						</svg>
						Изменить
					</button>
					<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only" title="Синхронизировать" disabled={busy || !sp.enabled} onclick={handleSpokeCheckin}>
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
							<path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" />
						</svg>
					</button>
					<details class="kl-more-menu">
						<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Удалить подключение">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
								<circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" />
							</svg>
						</summary>
						<div class="kl-more-menu-pop">
							<button type="button" class="kl-more-menu-item is-danger" disabled={busy} onclick={handleDisconnectSpoke}>Удалить подключение</button>
						</div>
					</details>
				</div>
			</div>

			{#if sp.pendingTransport}
				<div class="px-4 py-2 text-[13px] border-t flex items-center gap-2 flex-wrap" style="border-color: var(--border); background: var(--bg-subpanel);">
					<span class="kl-badge kl-badge-ok">✓ Готов к переходу</span>
					<span>
						Хаб готовит переход на <strong>{sp.pendingTransport.ascEnabled ? 'AmneziaWG' : 'WireGuard'}</strong>
						(<span class="tabular">:{sp.pendingTransport.listenPort}</span>) — узел переключится автоматически после применения на Хабе.
					</span>
				</div>
			{/if}

			{#if sp.enabled && sp.lastError}
				<div class="px-4 py-2 text-[13px] border-t" style="background: var(--err-soft); color: var(--err); border-color: var(--border);">
					Ошибка синхронизации: {sp.lastError}
				</div>
			{/if}

			<div
				class="kl-acc-bar"
				role="button"
				tabindex="0"
				onclick={() => (peersExpanded = !peersExpanded)}
				onkeydown={(e) => {
					if (e.key === 'Enter' || e.key === ' ') {
						e.preventDefault();
						peersExpanded = !peersExpanded;
					}
				}}
			>
				<span class="inline-flex items-center gap-2 font-medium flex-wrap">
					<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="transform: rotate({peersExpanded ? '0' : '-90'}deg); transition: transform 150ms">
						<polyline points="6 9 12 15 18 9" />
					</svg>
					<span>Доступные устройства ({availCount})</span>
					<span onclick={(e) => e.stopPropagation()} onkeydown={(e) => e.stopPropagation()} role="presentation">
						<InfoTip text="Список формируется на стороне Хаба. Доступ к другим узлам появляется, если администратор Хаба включил общение узлов." />
					</span>
					{#if onlineAvailCount > 0}
						<span style="color: var(--ok);">· {onlineAvailCount} в сети</span>
					{/if}
				</span>
				<span style="color: var(--text-faint);">{peersExpanded ? 'Свернуть' : 'Развернуть'}</span>
			</div>

			{#if peersExpanded}
				<div class="kl-col-head-bar kl-cols-node-peers">
					<div>Устройство</div>
					<div>Роль</div>
					<div>Доступные сети</div>
					<div class="text-right">Управление</div>
				</div>

				<!-- Строка 1: сам Хаб -->
				{@const hubOnline = sp.enabled && sp.online}
				{@const hubHasSubnets = sp.profile === 'bidirectional' && (sp.hubSubnets?.length ?? 0) > 0}
				<div class="kl-entity-row kl-cols-node-peers kl-hub-only-desktop">
					<div class="space-y-0.5 min-w-0">
						<div class="flex items-center gap-2">
							<span class="kl-status-dot" class:up={hubOnline}></span>
							<strong class="text-[14px] font-semibold truncate">{sp.hubName}</strong>
						</div>
						<div class="pl-4 text-[12px]">
							<button type="button" class="kl-copy-inline" onclick={() => void copyInline(sp.hubTunIp)}>{sp.hubTunIp}</button>
						</div>
					</div>
					<div><span class="kl-badge">Главный хаб</span></div>
					<div>
						{#if !hubHasSubnets}
							<span class="text-[12px]" style="color: var(--text-faint);">—</span>
						{:else}
							<div class="kl-subnet-grid">
								{#each sp.hubSubnets ?? [] as hs (hs)}
									{@const isConflict = (status.localSubnets ?? []).some((ls) => ls.cidr === hs)}
									{#if isConflict && sp.hubVirtualSubnet}
										<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(hs)}>{hs}</button>
										<span class="text-center" style="color: var(--text-faint);">→</span>
										<span>
											<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(sp.hubVirtualSubnet ?? '')}>{sp.hubVirtualSubnet}</button>
											<span style="color: var(--text-faint);"> вирт.</span>
										</span>
									{:else if !isConflict}
										<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(hs)}>{hs}</button>
										<span></span>
										<span></span>
									{/if}
								{/each}
							</div>
						{/if}
					</div>
					<div class="flex items-center gap-1.5 justify-end">
						{#if hubOnline && sp.profile === 'bidirectional'}
							<a class="kl-btn kl-btn-sm" href="http://{sp.hubTunIp}:{sp.hubKeenloomPort || 7780}" target="_blank" rel="noopener noreferrer" title="Открыть keenloom на Хабе">keenloom ↗</a>
							<a class="kl-btn kl-btn-sm" href="http://{sp.hubTunIp}:{sp.hubNdmsHttpPort || 80}" target="_blank" rel="noopener noreferrer" title="Открыть веб-интерфейс Keenetic на Хабе">Keenetic ↗</a>
						{:else}
							<span class="text-[12px]" style="color: var(--text-faint);">—</span>
						{/if}
					</div>
				</div>

				<!-- Mobile Hub peer row -->
				<div class="px-4 py-3 space-y-2 border-t kl-hub-only-mobile" style="border-color: var(--border);">
					<div class="space-y-0.5">
						<div class="flex items-center gap-2">
							<span class="kl-status-dot" class:up={hubOnline}></span>
							<strong class="text-[14px] font-semibold truncate">{sp.hubName}</strong>
							<span class="text-[12px]" style="color: {hubOnline ? 'var(--ok)' : 'var(--text-faint)'};">{hubOnline ? 'В сети' : 'Не в сети'}</span>
						</div>
						<div class="pl-4 text-[12px] flex flex-wrap items-center gap-x-2 gap-y-0.5">
							<button type="button" class="kl-copy-inline" onclick={() => void copyInline(sp.hubTunIp)}>{sp.hubTunIp}</button>
							<span style="color: var(--text-faint);">·</span>
							<span style="color: var(--text-muted);">Главный хаб</span>
						</div>
					</div>
					{#if hubHasSubnets}
						<div class="pt-2 pl-4 text-[12px] border-t" style="border-color: var(--border);">
							<div class="kl-subnet-grid">
								{#each sp.hubSubnets ?? [] as hs (hs)}
									{@const isConflict = (status.localSubnets ?? []).some((ls) => ls.cidr === hs)}
									{#if isConflict && sp.hubVirtualSubnet}
										<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(hs)}>{hs}</button>
										<span class="text-center" style="color: var(--text-faint);">→</span>
										<span>
											<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(sp.hubVirtualSubnet ?? '')}>{sp.hubVirtualSubnet}</button>
											<span style="color: var(--text-faint);"> вирт.</span>
										</span>
									{:else if !isConflict}
										<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(hs)}>{hs}</button>
										<span></span>
										<span></span>
									{/if}
								{/each}
							</div>
						</div>
					{/if}
					{#if hubOnline && sp.profile === 'bidirectional'}
						<div class="kl-mob-actions">
							<a class="kl-btn kl-btn-sm flex-1" href="http://{sp.hubTunIp}:{sp.hubKeenloomPort || 7780}" target="_blank" rel="noopener noreferrer">keenloom ↗</a>
							<a class="kl-btn kl-btn-sm flex-1" href="http://{sp.hubTunIp}:{sp.hubNdmsHttpPort || 80}" target="_blank" rel="noopener noreferrer">Keenetic ↗</a>
						</div>
					{/if}
				</div>

				<!-- Строки 2..N: соседние узлы Spoke-to-Spoke -->
				{#each remotePeers as rp (rp.id)}
					{@const rpOnline = sp.enabled && sp.online && rp.online}
					{@const rpOrigConflict = (status.localSubnets ?? [])[0]?.cidr || rp.virtualSourceBridge || 'Лок. сеть'}
					{@const rpHasSubnets = Boolean(rp.virtualSubnet || (rp.subnets && rp.subnets.length > 0))}

					<!-- Desktop peer row -->
					<div class="kl-entity-row kl-cols-node-peers kl-hub-only-desktop">
						<div class="space-y-0.5 min-w-0">
							<div class="flex items-center gap-2">
								<span class="kl-status-dot" class:up={rpOnline}></span>
								<strong class="text-[14px] font-semibold truncate">{rp.name}</strong>
							</div>
							<div class="pl-4 text-[12px]">
								<button type="button" class="kl-copy-inline" onclick={() => void copyInline(rp.tunnelIp)}>{rp.tunnelIp}</button>
							</div>
						</div>
						<div><span class="kl-badge">Узел</span></div>
						<div>
							{#if !rpHasSubnets}
								<span class="text-[12px]" style="color: var(--text-faint);">—</span>
							{:else}
								<div class="kl-subnet-grid">
									{#if rp.virtualSubnet}
										<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(rpOrigConflict)}>{rpOrigConflict}</button>
										<span class="text-center" style="color: var(--text-faint);">→</span>
										<span>
											<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(rp.virtualSubnet ?? '')}>{rp.virtualSubnet}</button>
											<span style="color: var(--text-faint);"> вирт.</span>
										</span>
									{/if}
									{#each rp.subnets ?? [] as rs (rs)}
										<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(rs)}>{rs}</button>
										<span></span>
										<span></span>
									{/each}
								</div>
							{/if}
						</div>
						<div class="flex items-center gap-1.5 justify-end">
							{#if rpOnline && rp.remoteAdmin}
								<a class="kl-btn kl-btn-sm" href="http://{rp.tunnelIp}:{rp.keenloomPort || 7780}" target="_blank" rel="noopener noreferrer" title="Открыть keenloom на узле {rp.name}">keenloom ↗</a>
								<a class="kl-btn kl-btn-sm" href="http://{rp.tunnelIp}:{rp.ndmsHttpPort || 80}" target="_blank" rel="noopener noreferrer" title="Открыть Keenetic на узле {rp.name}">Keenetic ↗</a>
							{:else}
								<span class="text-[12px]" style="color: var(--text-faint);">—</span>
							{/if}
						</div>
					</div>

					<!-- Mobile peer row -->
					<div class="px-4 py-3 space-y-2 border-t kl-hub-only-mobile" style="border-color: var(--border);">
						<div class="space-y-0.5">
							<div class="flex items-center gap-2">
								<span class="kl-status-dot" class:up={rpOnline}></span>
								<strong class="text-[14px] font-semibold truncate">{rp.name}</strong>
								<span class="text-[12px]" style="color: {rpOnline ? 'var(--ok)' : 'var(--text-faint)'};">{rpOnline ? 'В сети' : 'Не в сети'}</span>
							</div>
							<div class="pl-4 text-[12px] flex flex-wrap items-center gap-x-2 gap-y-0.5">
								<button type="button" class="kl-copy-inline" onclick={() => void copyInline(rp.tunnelIp)}>{rp.tunnelIp}</button>
								<span style="color: var(--text-faint);">·</span>
								<span style="color: var(--text-muted);">Узел</span>
							</div>
						</div>
						{#if rpHasSubnets}
							<div class="pt-2 pl-4 text-[12px] border-t" style="border-color: var(--border);">
								<div class="kl-subnet-grid">
									{#if rp.virtualSubnet}
										<button type="button" class="kl-copy-inline is-muted font-medium" onclick={() => void copyInline(rpOrigConflict)}>{rpOrigConflict}</button>
										<span class="text-center" style="color: var(--text-faint);">→</span>
										<span>
											<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(rp.virtualSubnet ?? '')}>{rp.virtualSubnet}</button>
											<span style="color: var(--text-faint);"> вирт.</span>
										</span>
									{/if}
									{#each rp.subnets ?? [] as rs (rs)}
										<button type="button" class="kl-copy-inline font-medium" onclick={() => void copyInline(rs)}>{rs}</button>
										<span></span>
										<span></span>
									{/each}
								</div>
							</div>
						{/if}
						{#if rpOnline && rp.remoteAdmin}
							<div class="kl-mob-actions">
								<a class="kl-btn kl-btn-sm flex-1" href="http://{rp.tunnelIp}:{rp.keenloomPort || 7780}" target="_blank" rel="noopener noreferrer">keenloom ↗</a>
								<a class="kl-btn kl-btn-sm flex-1" href="http://{rp.tunnelIp}:{rp.ndmsHttpPort || 80}" target="_blank" rel="noopener noreferrer">Keenetic ↗</a>
							</div>
						{/if}
					</div>
				{/each}
			{/if}
		</article>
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
						<label for="createHubName" class="kl-label">Название хаба</label>
						<input id="createHubName" class="kl-input" type="text" bind:value={hubName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="createHubHost" class="kl-label">Внешний адрес роутера</label>
							<InfoTip text="Белый IP или домен KeenDNS / Netcraze, который подставляется в ссылки подключения узлов." />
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
						<span class="kl-section-title">Домашняя сеть и правила</span>
					</div>
					<div class="flex flex-col gap-2">
						<div class="kl-label-row">
							<span class="kl-label">Домашняя сеть хаба</span>
							<InfoTip text="Сегменты этого роутера, доступные узлам с режимом «Обмен сетями»." />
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

					<div class="flex flex-col gap-3 pt-2 border-t" style="border-color: var(--border);">
						<label class="flex items-center justify-between gap-3 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Автоматически принимать подсети от узлов</span>
								<InfoTip text="Если выключено, новые подсети узла потребуют ручного подтверждения на Хабе." />
							</span>
							<input type="checkbox" switch bind:checked={hubAutoApprove} />
						</label>
						<label class="flex items-center justify-between gap-3 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Общение узлов между собой</span>
								<InfoTip text="Разрешает подключённым роутерам видеть устройства друг друга через хаб." />
							</span>
							<input type="checkbox" switch bind:checked={hubAllowS2S} />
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
					<label class="flex items-center justify-between gap-3 pt-2 border-t cursor-pointer" style="border-color: var(--border);">
						<span class="inline-flex items-center gap-1.5 text-[14px]">
							<span>Маскировка трафика AmneziaWG (ASC)</span>
							<InfoTip text="Включает встроенную обфускацию AmneziaWG в ядерном WireGuard KeeneticOS. Параметры ASC автоматически передаются узлам в ссылке подключения." />
						</span>
						<input type="checkbox" switch bind:checked={hubEnableASC} />
					</label>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(createHubDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
				{busy ? 'Создание…' : 'Создать хаб'}
			</button>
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

	<div class="px-5 pt-3.5 pb-1 flex items-center gap-3 text-[13px]">
		<div class="flex items-center gap-1.5 font-medium" style="color: {joinStep === 1 ? 'var(--accent)' : 'var(--ok)'};">
			<span
				class="w-5 h-5 rounded-full inline-flex items-center justify-center text-[11px] font-bold"
				style="background: {joinStep === 1 ? 'var(--accent)' : 'var(--ok)'}; color: #fff;"
			>{joinStep === 1 ? '1' : '✓'}</span>
			<span>Ссылка</span>
		</div>
		<div class="flex-1 h-px" style="background: var(--border);"></div>
		<div class="flex items-center gap-1.5 font-medium" style="color: {joinStep === 2 ? 'var(--accent)' : 'var(--text-muted)'};">
			<span
				class="w-5 h-5 rounded-full inline-flex items-center justify-center text-[11px] font-bold"
				style={joinStep === 2 ? 'background: var(--accent); color: #fff;' : 'border: 1px solid var(--border);'}
			>2</span>
			<span>Настройка</span>
		</div>
	</div>

	{#if joinStep === 1 || !decoded}
		<div class="p-5 flex flex-col gap-3">
			<div class="flex flex-col gap-1.5">
				<label for="inviteBox" class="kl-label">Ссылка-приглашение (<code class="mono">klhub://…</code>)</label>
				<textarea
					id="inviteBox"
					class="kl-input mono"
					rows="3"
					placeholder="Вставьте ссылку klhub://..."
					bind:value={inviteInput}
				></textarea>
				<span class="kl-hint">Скопируйте ссылку узла, созданного на главном роутере.</span>
			</div>
			<div class="flex justify-between items-center pt-2 border-t" style="border-color: var(--border);">
				<button type="button" class="kl-btn" onclick={() => closeDialog(joinHubDlg)}>Отмена</button>
				<button type="button" class="kl-btn kl-btn-primary" disabled={busy || !inviteInput.trim()} onclick={handleDecodeInvite}>
					{busy ? 'Проверка…' : 'Далее →'}
				</button>
			</div>
		</div>
	{:else}
		<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы подключения к хабу">
			<button type="button" role="tab" class="kl-tab" aria-selected={joinTab === 'main'} onclick={() => (joinTab = 'main')}>Основные</button>
			<button type="button" role="tab" class="kl-tab" aria-selected={joinTab === 'net'} onclick={() => (joinTab = 'net')}>Сеть и транспорт</button>
		</div>
		<form class="kl-dialog-form" onsubmit={handleConnectSpoke}>
			<div class="kl-dialog-body">
				{#if joinTab === 'main'}
					<div
						class="px-3.5 py-2.5 rounded-lg border flex flex-col gap-2"
						style="background: var(--accent-soft); border-color: var(--accent-border);"
					>
						<div class="flex items-center justify-between gap-3">
							<div class="min-w-0">
								<div class="font-semibold text-[14px] truncate">{decoded.invite.hubName}</div>
								<div class="mono text-[12px] truncate" style="color: var(--text-muted);">
									{decoded.invite.host}:{decoded.invite.port} · {decoded.invite.asc && (decoded.invite.asc.jc || decoded.invite.asc.s1 || decoded.invite.asc.h1) ? 'AmneziaWG' : 'WireGuard'}
								</div>
							</div>
							<button type="button" class="kl-btn kl-btn-sm shrink-0" onclick={() => (joinStep = 1)}>Изменить</button>
						</div>
						<div class="flex items-center justify-between gap-3 pt-2 border-t text-[12.5px]" style="border-color: var(--accent-border);">
							<div><span style="color: var(--text-muted);">Мой IP в хабе:</span> <strong class="mono">{decoded.invite.nodeTunIp}</strong></div>
							<div class="text-right"><span style="color: var(--text-muted);">Режим доступа:</span> <strong>{profileLabels[decoded.invite.profile] ?? decoded.invite.profile}</strong></div>
						</div>
					</div>

					<div class="kl-section">
						<div class="kl-section-head">
							<span class="kl-section-title">Домашняя сеть и доступ</span>
						</div>

						{#if decoded.conflictingCidrs && decoded.conflictingCidrs.length > 0}
							<div
								class="rounded-lg px-3.5 py-3 flex flex-col gap-2.5"
								style="background: var(--bg-subpanel); border: 1px solid color-mix(in srgb, var(--warn) 38%, var(--border)); border-left: 3px solid var(--warn);"
							>
								<div class="flex items-start gap-2 text-[13.5px] leading-snug">
									<span class="kl-badge kl-badge-warn shrink-0">Совпадают адреса</span>
									<span style="color: var(--text);">
										<code class="mono">{decoded.conflictingCidrs.join(', ')}</code> совпадает с сетью хаба.
									</span>
								</div>
								{#if decoded.suggestedVirtualSubnet}
									<div class="pt-2 border-t flex flex-col gap-1" style="border-color: var(--border);">
										<label class="flex items-center justify-between gap-3 cursor-pointer">
											<span class="text-[13.5px] font-medium">
												Автоматически развести адреса (<code class="mono">{spokeVirtualSubnet}</code>)
											</span>
											<input type="checkbox" switch bind:checked={spokeUseVirtual} />
										</label>
										<span class="text-[12.5px] leading-snug" style="color: var(--text-muted);">
											Устройства этого роутера будут открываться из хаба по адресам <code class="mono">{spokeVirtualSubnet.replace(/\.0\/\d+$/, '.X')}</code>.
										</span>
									</div>
								{/if}
							</div>
						{/if}

						<div class="flex flex-col gap-2">
							<div class="kl-label-row">
								<span class="kl-label">Домашняя сеть этого роутера</span>
								<InfoTip text="Выбранные сети будут автоматически переданы хабу после подключения." />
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

						<div class="flex items-center justify-between gap-3 pt-2 border-t" style="border-color: var(--border);">
							<div>
								<div class="text-[14px] font-medium">Удалённое управление</div>
								<div class="text-[12px]" style="color: var(--text-muted);">Доступ к keenloom, Keenetic, SSH и Telnet со стороны хаба и других узлов</div>
							</div>
							<input type="checkbox" switch bind:checked={spokeAllowAdmin} aria-label="Удалённое управление" />
						</div>
					</div>
				{:else}
					<div class="kl-section">
						<div class="kl-section-head">
							<span class="kl-section-title">Способ подключения</span>
						</div>
						<div class="flex flex-col gap-2">
							<div class="kl-label-row">
								<label for="spokeRouteModeSel" class="kl-label">Маршрут до хаба</label>
								<InfoTip text={routeModeTip} />
							</div>
							<select id="spokeRouteModeSel" class="kl-select" bind:value={spokeRouteMode}>
								<option value="direct">Напрямую (по умолчанию)</option>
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
											<label for="spokeEpOv" class="kl-label">Внутренний IP хаба</label>
											<InfoTip text="IP роутера-хаба внутри выбранного туннеля (например, его Bridge0 или шлюз VK TURN)." />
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
					</div>
				{/if}
			</div>
			<div class="kl-dialog-footer">
				<button type="button" class="kl-btn" onclick={() => (joinStep = 1)}>← Назад</button>
				<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>
					{busy ? 'Подключение…' : 'Подключиться'}
				</button>
			</div>
		</form>
	{/if}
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
							<label for="editHubHost" class="kl-label">Внешний адрес роутера</label>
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
						<span class="kl-section-title">Домашняя сеть и правила</span>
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
					<div class="flex flex-col gap-3 pt-2 border-t" style="border-color: var(--border);">
						<label class="flex items-center justify-between gap-3 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Автоматически принимать подсети от узлов</span>
								<InfoTip text="Если выключено, новые подсети узла потребуют ручного подтверждения на Хабе." />
							</span>
							<input type="checkbox" switch bind:checked={hubAutoApprove} />
						</label>
						<label class="flex items-center justify-between gap-3 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Общение узлов между собой</span>
								<InfoTip text="Разрешает подключённым роутерам видеть устройства друг друга через хаб." />
							</span>
							<input type="checkbox" switch bind:checked={hubAllowS2S} />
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
						<label class="flex items-center justify-between gap-3 pt-1 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Маскировка трафика AmneziaWG (ASC)</span>
								<InfoTip text="При выключении параметры ASC сохраняются в конфиге, чтобы повторное включение не меняло ссылку подключения." />
							</span>
							<input type="checkbox" switch bind:checked={hubEnableASC} />
						</label>
						{#if hubEnableASC && status.hub.hasSavedAsc && !status.hub.wgAscEnabled && !hubDraftASC}
							<div class="kl-hint">
								Будут восстановлены ранее сохранённые параметры ASC — ранее подключённые AWG-узлы не потребуют новой ссылки.
							</div>
						{/if}
						{#if hubEnableASC}
							{@const shownAsc = hubDraftASC ?? status.hub.wgSavedAsc ?? status.hub.wgAsc ?? null}
							<details class="rounded-lg border overflow-hidden" style="border-color: var(--border); background: var(--bg-subpanel);">
								<summary class="px-3 py-2 text-[13px] font-medium flex items-center justify-between gap-2 cursor-pointer select-none">
									<span class="flex items-center gap-2 min-w-0 flex-wrap">
										<span>Параметры ASC</span>
										{#if shownAsc}
											<span class="kl-badge mono">Jc={shownAsc.jc} · S1={shownAsc.s1} · S2={shownAsc.s2}</span>
										{:else}
											<span class="kl-badge">Сгенерируются автоматически</span>
										{/if}
										{#if hubDraftASC}
											<span class="kl-badge kl-badge-warn">Новый набор</span>
										{/if}
									</span>
									<span class="text-[12px] shrink-0" style="color: var(--text-muted);">Показать ▾</span>
								</summary>
								<div class="px-3 pb-3 pt-2.5 border-t flex flex-col gap-2.5" style="border-color: var(--border);">
									{#if shownAsc}
										{@const ascFields: Array<{ key: keyof HubWGASC; label: string; min: number; max: number }> = [
											{ key: 'jc', label: 'Jc', min: 1, max: 128 },
											{ key: 'jmin', label: 'Jmin', min: 1, max: 1280 },
											{ key: 'jmax', label: 'Jmax', min: 1, max: 1280 },
											{ key: 's1', label: 'S1', min: 0, max: 1132 },
											{ key: 's2', label: 'S2', min: 0, max: 1188 },
											{ key: 'h1', label: 'H1', min: 5, max: 2147483647 },
											{ key: 'h2', label: 'H2', min: 5, max: 2147483647 },
											{ key: 'h3', label: 'H3', min: 5, max: 2147483647 },
											{ key: 'h4', label: 'H4', min: 5, max: 2147483647 }
										]}
										<div class="grid grid-cols-3 sm:grid-cols-5 gap-1.5">
											{#each ascFields as f (f.key)}
												<label class="px-2 py-1 rounded border flex flex-col gap-0.5 cursor-text" style="border-color: var(--border); background: var(--surface);">
													<span class="text-[11px] leading-none" style="color: var(--text-muted);">{f.label}</span>
													<input
														type="number"
														class="mono text-[12px] w-full bg-transparent border-0 outline-none p-0 leading-tight"
														style="color: var(--text);"
														min={f.min}
														max={f.max}
														value={shownAsc[f.key] ?? 0}
														oninput={(e) => updateDraftASCField(f.key, (e.currentTarget as HTMLInputElement).value)}
													/>
												</label>
											{/each}
										</div>
									{:else}
										<div class="kl-hint">
											Параметры обфускации будут сгенерированы автоматически при сохранении, либо нажмите «Новый набор», чтобы просмотреть и отредактировать их заранее.
										</div>
									{/if}
									<div class="flex items-center justify-end gap-1.5 pt-0.5">
										{#if hubDraftASC}
											<button type="button" class="kl-btn kl-btn-sm whitespace-nowrap" onclick={() => (hubDraftASC = null)}>
												Вернуть прежний
											</button>
										{/if}
										<button type="button" class="kl-btn kl-btn-sm whitespace-nowrap" onclick={() => (hubDraftASC = generateClientASC())}>
											↻ Новый набор (ротация)
										</button>
									</div>
								</div>
							</details>
						{/if}
						{#if editHubTransportChanged && status.hub.nodes.length > 0}
							<div class="p-3 rounded-lg border flex flex-col gap-2 text-[13px]" style="border-color: var(--border); background: var(--bg-subpanel);">
								<div class="font-semibold">
									У Хаба подключено узлов: {status.hub.nodes.length}
								</div>
								<label class="flex items-start gap-2 cursor-pointer">
									<input type="radio" name="hubTransportMode" checked={hubStageTransport} onchange={() => (hubStageTransport = true)} class="mt-0.5" />
									<span>
										<strong>Плавный переход без обрыва (рекомендуется)</strong> — сначала передать новые параметры онлайн-узлам через check-in, затем переключить Хаб одной кнопкой.
									</span>
								</label>
								<label class="flex items-start gap-2 cursor-pointer">
									<input type="radio" name="hubTransportMode" checked={!hubStageTransport} onchange={() => (hubStageTransport = false)} class="mt-0.5" />
									<span>
										<strong>Применить сразу</strong> — текущие узлы потеряют связь до обновления ссылки <code class="mono">klhub://</code> на каждом узле.
									</span>
								</label>
							</div>
						{/if}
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
	class="kl-dialog"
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
					<label class="flex items-center justify-between gap-3 pt-2 border-t cursor-pointer" style="border-color: var(--border);">
						<span class="text-[14px]">Общение узлов между собой</span>
						<input type="checkbox" switch bind:checked={newNodeS2S} />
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
	class="kl-dialog"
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
				{#if status?.hub?.allowSpokeToSpoke}
					<label class="flex items-center justify-between gap-3 pt-2 border-t cursor-pointer" style="border-color: var(--border);">
						<span class="text-[14px]">Общение узлов между собой</span>
						<input type="checkbox" switch bind:checked={editNodeS2S} />
					</label>
				{/if}
			</div>
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(editNodeDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>Сохранить</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Редактировать подключение Узла (Spoke, 2 таба как в VK TURN) -->
<dialog
	bind:this={editSpokeDlg}
	aria-labelledby="editSpokeTitle"
	class="kl-dialog kl-dialog-top"
	style="width: min(560px, calc(100vw - 24px));"
	onclick={(e) => onBackdropClick(e, editSpokeDlg)}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<div class="flex items-center gap-2 min-w-0">
			<h2 id="editSpokeTitle" class="text-[16px] font-bold m-0 truncate">Настройки подключения</h2>
			{#if status?.spoke}
				<span class="kl-proto-tag">
					{status.spoke.asc && (status.spoke.asc.jc || status.spoke.asc.s1 || status.spoke.asc.h1) ? 'AmneziaWG' : 'WireGuard'}
				</span>
			{/if}
		</div>
		<button type="button" class="kl-icon-btn" aria-label="Закрыть" onclick={() => closeDialog(editSpokeDlg)}>✕</button>
	</div>
	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы настроек подключения">
		<button type="button" role="tab" class="kl-tab" aria-selected={editSpokeTab === 'main'} onclick={() => (editSpokeTab = 'main')}>Подсети и доступ</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={editSpokeTab === 'conn'} onclick={() => (editSpokeTab = 'conn')}>Подключение</button>
	</div>
	<form class="kl-dialog-form" onsubmit={handleUpdateSpoke}>
		<div class="kl-dialog-body">
			{#if editSpokeTab === 'main'}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Домашняя сеть этого роутера</span>
						<InfoTip text="Выбранные сегменты будут доступны со стороны Хаба. Если подсеть совпадает с Хабом, используется виртуальная подсеть 1:1." />
					</div>
					<div class="flex flex-wrap gap-2">
						{#each status?.localSubnets ?? [] as sub (sub.cidr)}
							{@const isConflict = status?.spoke?.hubSubnets?.includes(sub.cidr) ?? false}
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
					<div class="flex flex-col gap-2.5 pt-2 border-t" style="border-color: var(--border);">
						<label class="flex items-center justify-between gap-3 cursor-pointer">
							<span class="inline-flex items-center gap-1.5 text-[14px]">
								<span>Виртуальная подсеть 1:1</span>
								<InfoTip text="Включается при совпадении локальной подсети с Хабом (например 10.100.2.0/24): последний октет устройств сохраняется 1-в-1." />
							</span>
							<input
								type="checkbox"
								switch
								checked={editSpokeUseVirtual}
								onchange={(e) => {
									editSpokeUseVirtual = (e.currentTarget as HTMLInputElement).checked;
									if (editSpokeUseVirtual && !editSpokeVirtual.trim()) {
										editSpokeVirtual = '10.100.2.0/24';
									}
								}}
							/>
						</label>
						{#if editSpokeUseVirtual}
							<input id="editSpokeVirt" class="kl-input mono" type="text" placeholder="10.100.2.0/24" bind:value={editSpokeVirtual} />
						{/if}
					</div>
					<label class="flex items-center justify-between gap-3 pt-2 border-t cursor-pointer" style="border-color: var(--border);">
						<span class="inline-flex items-center gap-1.5 text-[14px]">
							<span>Удалённое управление</span>
							<InfoTip text="Открывает доступ к веб-панелям keenloom, Keenetic и SSH этого роутера со стороны Хаба." />
						</span>
						<input type="checkbox" switch bind:checked={editSpokeAdmin} />
					</label>
				</div>
			{:else}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Способ подключения</span>
						<InfoTip text={routeModeTip} />
					</div>
					<select class="kl-select" bind:value={editSpokeRouteMode}>
						<option value="direct">Напрямую ({status?.spoke?.hubHost}:{status?.spoke?.port})</option>
						<option value="tunnel" disabled={spokeExits.length === 0}>
							Через существующий туннель {spokeExits.length === 0 ? '(нет активных туннелей)' : ''}
						</option>
					</select>

					{#if editSpokeRouteMode === 'tunnel'}
						<label class="flex flex-col gap-1.5 kl-label">
							Клиентский туннель (например, VK TURN)
							<select class="kl-select" bind:value={editSpokeViaExit}>
								{#each spokeExits as ex (ex.ndmsIface)}
									<option value={ex.ndmsIface}>{ex.name} ({ex.ndmsIface})</option>
								{/each}
							</select>
						</label>
						<label class="flex flex-col gap-1.5 kl-label">
							Внутренний IP Хаба внутри туннеля
							<input class="kl-input mono" type="text" placeholder="192.168.1.1 или 10.77.66.1" bind:value={editSpokeEndpointOverride} />
						</label>
					{/if}

					{#if status?.spoke}
						<div class="grid grid-cols-2 gap-3 pt-1">
							<div class="p-3 rounded-lg border" style="border-color: var(--border); background: var(--bg-subpanel);">
								<div class="text-[12px]" style="color: var(--text-muted);">Интерфейс NDMS</div>
								<div class="mono font-semibold mt-0.5">{status.spoke.ndmsIface || '—'}</div>
							</div>
							<div class="p-3 rounded-lg border" style="border-color: var(--border); background: var(--bg-subpanel);">
								<div class="text-[12px]" style="color: var(--text-muted);">IP в туннеле</div>
								<div class="mono font-semibold mt-0.5">{status.spoke.nodeTunIp}</div>
							</div>
						</div>
					{/if}
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Обновить подключение по ссылке klhub://</span>
						<InfoTip text="Позволяет применить обновлённую ссылку с Хаба (новый порт, режим WG/AWG или адрес) без удаления узла и сброса выбранных подсетей." />
					</div>
					<textarea
						class="kl-input mono text-[12px]"
						rows="2"
						placeholder="Вставьте обновлённую ссылку klhub://... (необязательно)"
						bind:value={editSpokeInvite}
					></textarea>
					<div class="kl-hint">
						Локальные подсети, виртуальная подсеть и маршрут через туннель будут сохранены.
					</div>
				</div>
			{/if}
		</div>
		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => closeDialog(editSpokeDlg)}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={busy}>Сохранить</button>
		</div>
	</form>
</dialog>

<!-- Модалка: Ссылка подключения узла -->
<dialog
	bind:this={inviteDlg}
	aria-labelledby="inviteDlgTitle"
	class="kl-dialog"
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
