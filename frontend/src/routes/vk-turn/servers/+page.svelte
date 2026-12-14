<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { api, APIError, type ExternalHostInfo, type InstanceView, type RouterDNSInfo, type ServerPresence } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { vkTurn } from '$lib/vkturn.svelte';
	import { copyText } from '$lib/clipboard';
	import InfoTip from '$lib/components/InfoTip.svelte';

	const WORKER_PRESETS = [9, 18, 27, 36];

	function archDefaultWorkers(): number {
		return app.getComponent('vk-turn')?.summary?.counts?.defaultWorkers ?? 27;
	}

	function isCoreInstalled(engine: string): boolean {
		const cores = app.getComponent('vk-turn')?.cores;
		if (!cores || cores.length === 0) return true;
		const found = cores.find((c) => c.engine === engine);
		return found ? found.installed : true;
	}

	function accLabel(id: string): string {
		return accounts.find((a) => a.id === id)?.label || id;
	}

	let expandedServers = $state<Record<string, boolean>>({});

	async function copyInline(val: string) {
		if (!val || val === '—') return;
		const ok = await copyText(val);
		if (ok) app.notifySuccess(`Скопировано: ${val}`);
	}

	const servers = $derived(vkTurn.servers);
	const accounts = $derived(vkTurn.accounts);
	const policies = $derived(vkTurn.policies);
	const loading = $derived(!vkTurn.loaded && vkTurn.loading);

	function policyLabel(id: string): string {
		const found = policies.find((p) => p.id === id);
		return found?.description?.trim() || id;
	}

	// Unified Live Log Modal (SSE + tail + PID in header)
	let logDlg: HTMLDialogElement | undefined;
	let logInstId = $state('');
	let logTitle = $state('');
	let logPid = $state<number | undefined>(undefined);
	let logState = $state('');
	let logLines = $state<string[]>([]);
	let logPreEl: HTMLPreElement | undefined;
	let unsubLogSSE: (() => void) | null = null;

	let presence = $state<Record<string, ServerPresence>>({});
	let presenceTimer: ReturnType<typeof setInterval> | null = null;
	let presenceInFlight = false;

	function formatTraffic(bytes: number): string {
		if (!Number.isFinite(bytes) || bytes <= 0) return '0 Б';
		if (bytes < 1024) return `${bytes} Б`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} КБ`;
		if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} МБ`;
		return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} ГБ`;
	}

	async function refreshPresence() {
		if (presenceInFlight) return;
		if (!servers.some((s) => s.runtime.state === 'up')) {
			if (Object.keys(presence).length > 0) presence = {};
			return;
		}
		presenceInFlight = true;
		try {
			presence = await api.serversPresence();
		} catch {
			// keep last snapshot on transient error
		} finally {
			presenceInFlight = false;
		}
	}

	type QwdttServerMode = 'dual' | 'raw' | 'wg';
	type ServerDNSMode = 'auto' | 'custom' | 'passthrough';

	function normalizeDNSMode(cfg: Record<string, unknown> | undefined): ServerDNSMode {
		const m = String(cfg?.dnsMode ?? '').toLowerCase();
		if (m === 'auto' || m === 'custom' || m === 'passthrough') return m;
		const dns = String(cfg?.dns ?? '').trim();
		if (dns && dns !== '8.8.8.8') return 'custom';
		return 'auto';
	}

	function normalizeQwdttMode(raw: unknown): QwdttServerMode {
		const m = String(raw ?? '').toLowerCase();
		if (m === 'wg') return 'wg';
		if (m === 'dual') return 'dual';
		return 'raw';
	}

	function modeBadgeLabel(mode: QwdttServerMode): string {
		if (mode === 'dual') return 'RAW + WG';
		if (mode === 'wg') return 'WG';
		return 'RAW';
	}

	let addDlg: HTMLDialogElement | undefined;
	let addTab = $state<'main' | 'net'>('main');
	let srvName = $state('server-qwdtt');
	let srvEngine = $state('qwdtt');
	let srvMode = $state<QwdttServerMode>('dual');
	let srvHost = $state('');
	let srvUdp = $state(56000);
	let srvWgPort = $state(56001);
	let srvDirectPort = $state(56002);
	let srvRawPort = $state(56003);
	let srvWgPortCustomized = $state(false);
	let srvDirectPortCustomized = $state(false);
	let srvRawPortCustomized = $state(false);
	let srvBind = $state(56000);
	let srvSubnet = $state('10.77.66.1/24');
	let srvDnsMode = $state<ServerDNSMode>('auto');
	let srvDns = $state('');
	let srvDnsIntercept = $state(true);
	let srvAccessMode = $state<'full' | 'internet'>('full');
	let srvRoutingPolicy = $state('');
	let srvDefaultVkHash = $state('');
	let srvAccIds = $state<string[]>([]);
	let creating = $state(false);
	let loadingSuggest = $state(false);
	let detectingHost = $state(false);
	let hostInfo = $state<ExternalHostInfo | null>(null);
	let dnsInfo = $state<RouterDNSInfo | null>(null);

	let editDlg: HTMLDialogElement | undefined;
	let editTab = $state<'main' | 'net'>('main');
	let editId = $state('');
	let editEngine = $state('mrtt');
	let editMode = $state<QwdttServerMode>('raw');
	let editName = $state('');
	let editHost = $state('');
	let editUdp = $state(56000);
	let editWgPort = $state(56001);
	let editDirectPort = $state(56002);
	let editRawPort = $state(56003);
	let editBind = $state(56000);
	let editSubnet = $state('10.77.66.1/24');
	let editDnsMode = $state<ServerDNSMode>('auto');
	let editDns = $state('');
	let editDnsIntercept = $state(true);
	let editAccessMode = $state<'full' | 'internet'>('full');
	let editRoutingPolicy = $state('');
	let editDefaultVkHash = $state('');
	let editAccIds = $state<string[]>([]);
	let savingEdit = $state(false);

	let userDlg: HTMLDialogElement | undefined;
	let userSrvId = $state('');
	let userSrvName = $state('');
	let userSrvEngine = $state('mrtt');
	let userName = $state('');
	let userWorkers = $state(27);
	let addingUser = $state(false);

	let editUserDlg: HTMLDialogElement | undefined;
	let editUserSrvId = $state('');
	let editUserSrvName = $state('');
	let editUserSrvEngine = $state('mrtt');
	let editUserId = $state('');
	let editUserName = $state('');
	let editUserWorkers = $state(27);
	let savingUser = $state(false);
	let rotatingUserId = $state('');

	let linkDlg: HTMLDialogElement | undefined;
	let activeLinkTitle = $state('');
	let activeLinkPrimaryLabel = $state('MRTT');
	let activeLink = $state('');
	let activeLinkQR = $state('');
	let activeIosLink = $state('');
	let activeIosLinkLabel = $state('WDTT');
	let activeIosLinkQR = $state('');
	let activeLinkFormat = $state<'primary' | 'ios'>('primary');
	let linkCopied = $state(false);
	let copyResetTimer: ReturnType<typeof setTimeout> | null = null;

	const displayedLink = $derived(activeLinkFormat === 'ios' && activeIosLink ? activeIosLink : activeLink);
	const displayedLinkQR = $derived(activeLinkFormat === 'ios' && activeIosLinkQR ? activeIosLinkQR : activeLinkQR);

	const upServers = $derived(servers.filter((s) => s.runtime.state === 'up').length);
	const totalUsers = $derived(servers.reduce((acc, s) => acc + (s.users?.length ?? 0), 0));
	const primaryHost = $derived(
		servers.map((s) => String(s.config?.externalHost ?? '')).find((h) => h.trim() !== '') || '—'
	);

	const addAdvPreview = $derived(
		srvEngine === 'qwdtt'
			? `${modeBadgeLabel(srvMode)} · ${
					srvMode === 'dual'
						? `:${srvUdp}/${srvDirectPort}/${srvRawPort}`
						: srvMode === 'wg'
							? `:${srvUdp}/${srvDirectPort}`
							: `:${srvUdp}/${srvRawPort}`
				} · ${srvSubnet}`
			: `:${srvUdp} · ${srvSubnet}`
	);

	$effect(() => {
		if (!logInstId) return;
		const cur = servers.find((s) => s.id === logInstId);
		if (cur) {
			logPid = cur.runtime.pid;
			logState = cur.runtime.state;
		}
	});

	async function load() {
		await vkTurn.refreshInstances();
	}

	async function refreshLogModal() {
		if (!logInstId) return;
		try {
			const res = await api.instanceLogs(logInstId, 200);
			logLines = res.lines ?? [];
			await tick();
			if (logPreEl) logPreEl.scrollTop = logPreEl.scrollHeight;
		} catch {
			logLines = [];
		}
	}

	async function openLogs(s: InstanceView) {
		logInstId = s.id;
		logTitle = `${s.name} (${s.engine.toUpperCase()})`;
		logPid = s.runtime.pid;
		logState = s.runtime.state;
		logDlg?.showModal();
		await refreshLogModal();
	}

	async function copyLog() {
		const ok = await copyText(logLines.join('\n'), logDlg);
		app.notify(ok ? 'Лог скопирован' : 'Не удалось скопировать лог');
	}

	onMount(() => {
		void vkTurn.ensureLoaded().then(() => void refreshPresence());
		unsubLogSSE = app.onSSE('log.line', (raw) => {
			const msg = raw as { instanceId?: string; ts?: string; line?: string } | null;
			if (!msg || !logInstId || msg.instanceId !== logInstId) return;
			logLines = [...logLines, `${msg.ts ?? ''} ${msg.line ?? ''}`].slice(-300);
			void tick().then(() => {
				if (logPreEl) logPreEl.scrollTop = logPreEl.scrollHeight;
			});
		});
		const onVis = () => {
			if (typeof document !== 'undefined' && document.visibilityState === 'visible') {
				void refreshPresence();
			}
		};
		const onDocClick = (e: MouseEvent) => {
			const target = e.target as HTMLElement | null;
			document.querySelectorAll('details.kl-more-menu[open]').forEach((el) => {
				if (!target || !el.contains(target) || target.closest('.kl-more-menu-item')) {
					el.removeAttribute('open');
				}
			});
		};
		if (typeof document !== 'undefined') {
			document.addEventListener('visibilitychange', onVis);
			document.addEventListener('click', onDocClick);
		}
		presenceTimer = setInterval(() => {
			if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;
			void refreshPresence();
		}, 5000);
		return () => {
			if (typeof document !== 'undefined') {
				document.removeEventListener('visibilitychange', onVis);
				document.removeEventListener('click', onDocClick);
			}
		};
	});

	onDestroy(() => {
		unsubLogSSE?.();
		unsubLogSSE = null;
		if (presenceTimer) {
			clearInterval(presenceTimer);
			presenceTimer = null;
		}
		if (copyResetTimer) clearTimeout(copyResetTimer);
	});

	async function applySuggestion(engine: string, preserveHost = false) {
		loadingSuggest = true;
		try {
			const s = await api.suggestServer(engine);
			srvName = s.name;
			srvUdp = s.udpPort;
			srvWgPort = s.wgPort || s.udpPort + 1;
			srvDirectPort = s.directPort || s.udpPort + 2;
			srvRawPort = s.rawPort || s.udpPort + 3;
			srvWgPortCustomized = false;
			srvDirectPortCustomized = false;
			srvRawPortCustomized = false;
			if (engine === 'mrtt' && s.bindPort) {
				srvBind = s.bindPort;
			}
			srvSubnet = s.subnet;
			if (!preserveHost && s.externalHost && !srvHost.trim()) {
				srvHost = s.externalHost;
			}
		} catch {
			// keep current defaults
		} finally {
			loadingSuggest = false;
		}
	}

	async function detectExternalHost(target: 'add' | 'edit', silentIfEmpty = false) {
		detectingHost = true;
		try {
			const info = await api.detectExternalHost();
			hostInfo = info;
			if (info.recommended) {
				if (target === 'add') {
					if (!silentIfEmpty || !srvHost.trim()) srvHost = info.recommended;
				} else {
					editHost = info.recommended;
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

	async function ensureDnsInfo() {
		if (dnsInfo) return;
		try {
			dnsInfo = await api.dnsInfo();
		} catch {
			// non-fatal
		}
	}

	const dnsQuickChips = $derived.by(() => {
		const out: { label: string; value: string }[] = [];
		const seen = new Set<string>();
		const push = (label: string, value: string) => {
			if (!value || seen.has(value)) return;
			seen.add(value);
			out.push({ label, value });
		};
		if (dnsInfo?.bridgeIp) {
			push(dnsInfo.opkgDnsOverride ? `Роутер / Entware (${dnsInfo.bridgeIp})` : `Роутер (${dnsInfo.bridgeIp})`, dnsInfo.bridgeIp);
		}
		for (const l of dnsInfo?.localListeners ?? []) {
			if (l.endsWith(':53') && dnsInfo?.bridgeIp && l === `${dnsInfo.bridgeIp}:53`) continue;
			push(`Локальный (${l})`, l);
		}
		for (const ns of dnsInfo?.nameServers ?? []) {
			push(`DNS роутера (${ns})`, ns);
		}
		push('Cloudflare (1.1.1.1)', '1.1.1.1');
		push('Google (8.8.8.8)', '8.8.8.8');
		return out;
	});

	async function openAdd() {
		addTab = 'main';
		srvMode = 'dual';
		srvWgPortCustomized = false;
		srvDirectPortCustomized = false;
		srvRawPortCustomized = false;
		srvDnsMode = 'auto';
		srvDns = '';
		srvDnsIntercept = true;
		srvAccessMode = 'full';
		srvRoutingPolicy = '';
		srvDefaultVkHash = '';
		hostInfo = null;
		addDlg?.showModal();
		void ensureDnsInfo();
		await applySuggestion(srvEngine, false);
		if (!srvHost.trim()) {
			void detectExternalHost('add', true);
		}
	}

	function toggleAcc(id: string) {
		srvAccIds = srvAccIds.includes(id) ? srvAccIds.filter((x) => x !== id) : [...srvAccIds, id];
	}

	function toggleEditAcc(id: string) {
		editAccIds = editAccIds.includes(id) ? editAccIds.filter((x) => x !== id) : [...editAccIds, id];
	}

	async function createServer(e: SubmitEvent) {
		e.preventDefault();
		creating = true;
		try {
			const cfg: Record<string, unknown> = {
				externalHost: srvHost.trim(),
				udpPort: Number(srvUdp),
				subnet: srvSubnet.trim(),
				dnsMode: srvDnsMode,
				dns: srvDnsMode === 'auto' ? '' : srvDns.trim(),
				dnsIntercept: srvDnsMode === 'passthrough' ? false : srvDnsIntercept,
				accessMode: srvAccessMode,
				routingPolicy: srvRoutingPolicy
			};
			if (srvEngine === 'mrtt') {
				cfg.bindPort = Number(srvBind);
			} else {
				cfg.mode = srvMode;
				if (srvMode === 'wg' || srvMode === 'dual') {
					cfg.wgPort = Number(srvWgPort);
					cfg.directPort = Number(srvDirectPort) > 0 ? Number(srvDirectPort) : -1;
				}
				if (srvMode === 'raw' || srvMode === 'dual') {
					cfg.rawPort = Number(srvRawPort);
				}
				if (srvDefaultVkHash.trim()) cfg.defaultVkHash = srvDefaultVkHash.trim();
			}
			await api.createInstance({
				name: srvName.trim(),
				role: 'server',
				engine: srvEngine,
				enabled: false,
				ifaceMode: 'rawtun',
				authMode: 'server_binding',
				accountIds: srvEngine === 'mrtt' ? srvAccIds : [],
				provider: 'vk',
				config: cfg
			});
			addDlg?.close();
			app.notifySuccess('Сервер создан');
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка создания сервера');
		} finally {
			creating = false;
		}
	}

	function openEdit(s: InstanceView) {
		editTab = 'main';
		editId = s.id;
		editEngine = s.engine;
		editMode = normalizeQwdttMode(s.config?.mode);
		editName = s.name;
		editHost = String(s.config?.externalHost ?? '');
		editUdp = Number(s.config?.udpPort ?? 56000);
		editWgPort = Number(s.config?.wgPort || editUdp + 1);
		editDirectPort =
			typeof s.config?.directPort === 'number' && s.config.directPort < 0
				? 0
				: Number(s.config?.directPort || editUdp + 2);
		editRawPort = Number(s.config?.rawPort || editUdp + 3);
		editBind = Number(s.config?.bindPort ?? editUdp);
		editSubnet = String(s.config?.subnet ?? '10.77.66.1/24');
		editDnsMode = normalizeDNSMode(s.config);
		editDns = editDnsMode === 'auto' ? '' : String(s.config?.dns ?? '');
		editDnsIntercept =
			editDnsMode === 'passthrough'
				? false
				: typeof s.config?.dnsIntercept === 'boolean'
					? s.config.dnsIntercept
					: true;
		editAccessMode = s.config?.accessMode === 'internet' ? 'internet' : 'full';
		editRoutingPolicy = String(s.config?.routingPolicy ?? '');
		editDefaultVkHash = String(s.config?.defaultVkHash ?? '');
		editAccIds = [...(s.accountIds ?? [])];
		hostInfo = null;
		editDlg?.showModal();
		void ensureDnsInfo();
	}

	async function saveEdit(e: SubmitEvent) {
		e.preventDefault();
		savingEdit = true;
		try {
			const cfg: Record<string, unknown> = {
				externalHost: editHost.trim(),
				udpPort: Number(editUdp),
				subnet: editSubnet.trim(),
				dnsMode: editDnsMode,
				dns: editDnsMode === 'auto' ? '' : editDns.trim(),
				dnsIntercept: editDnsMode === 'passthrough' ? false : editDnsIntercept,
				accessMode: editAccessMode,
				routingPolicy: editRoutingPolicy
			};
			if (editEngine === 'mrtt') {
				cfg.bindPort = Number(editBind);
			} else {
				cfg.mode = editMode;
				if (editMode === 'wg' || editMode === 'dual') {
					cfg.wgPort = Number(editWgPort);
					cfg.directPort = Number(editDirectPort) > 0 ? Number(editDirectPort) : -1;
				}
				if (editMode === 'raw' || editMode === 'dual') {
					cfg.rawPort = Number(editRawPort);
				}
				cfg.defaultVkHash = editDefaultVkHash.trim();
			}
			await api.updateInstance(editId, {
				name: editName.trim(),
				accountIds: editEngine === 'mrtt' ? editAccIds : [],
				config: cfg
			});
			editDlg?.close();
			app.notifySuccess('Настройки сервера обновлены');
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка сохранения сервера');
		} finally {
			savingEdit = false;
		}
	}

	async function toggleStartStop(s: InstanceView) {
		try {
			if (s.enabled) await api.stopInstance(s.id);
			else await api.startInstance(s.id);
			await load();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка управления сервером');
			await load();
		}
	}

	function openAddUser(srv: InstanceView) {
		userSrvId = srv.id;
		userSrvName = srv.name;
		userSrvEngine = srv.engine;
		userName = `Клиент #${(srv.users?.length ?? 0) + 1}`;
		userWorkers = archDefaultWorkers();
		userDlg?.showModal();
	}

	function openEditUser(srv: InstanceView, u: { id: string; name: string; maxWorkers: number }) {
		editUserSrvId = srv.id;
		editUserSrvName = srv.name;
		editUserSrvEngine = srv.engine;
		editUserId = u.id;
		editUserName = u.name;
		editUserWorkers = Number(u.maxWorkers || archDefaultWorkers());
		editUserDlg?.showModal();
	}

	async function toggleUserEnabled(srv: InstanceView, u: { id: string; name: string; enabled: boolean }) {
		const activeOthers = (srv.users ?? []).filter((x) => x.id !== u.id && x.enabled).length;
		try {
			await api.updateServerUser(srv.id, u.id, { enabled: !u.enabled });
			if (u.enabled && srv.enabled && activeOthers === 0) {
				app.notify(`Сервер «${srv.name}» остановлен: отключён последний активный пользователь`, 'warn');
			} else {
				app.notify(u.enabled ? `Пользователь «${u.name}» отключён` : `Пользователь «${u.name}» включён`);
			}
			await load();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка переключения пользователя');
			await load();
		}
	}

	async function submitEditUser(e: SubmitEvent) {
		e.preventDefault();
		savingUser = true;
		try {
			await api.updateServerUser(editUserSrvId, editUserId, {
				name: editUserName.trim() || 'Клиент',
				maxWorkers: Number(editUserWorkers)
			});
			editUserDlg?.close();
			app.notify(`Пользователь «${editUserName.trim()}» обновлён`);
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка обновления пользователя');
		} finally {
			savingUser = false;
		}
	}

	async function rotateUserKey(srv: InstanceView, u: { id: string; name: string }) {
		if (!confirm(`Перевыпустить ключ для «${u.name}»?\nСтарая ссылка и QR-код перестанут работать.`)) {
			return;
		}
		rotatingUserId = u.id;
		try {
			const res = await api.rotateServerUserKey(srv.id, u.id);
			app.notify(`Ключ для «${u.name}» перевыпущен`);
			await load();
			if (res.link) {
				activeLinkTitle = `${srv.name} · ${u.name} (новый ключ)`;
				activeLinkPrimaryLabel = srv.engine === 'qwdtt' ? 'qWDTT' : 'MRTT';
				activeLink = res.link;
				activeLinkQR = res.qrDataUrl ?? '';
				activeIosLink = res.iosLink ?? '';
				activeIosLinkLabel = res.iosLinkLabel || 'WDTT';
				activeIosLinkQR = res.iosQrDataUrl ?? '';
				activeLinkFormat = 'primary';
				linkCopied = false;
				linkDlg?.showModal();
			}
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка перевыпуска ключа');
		} finally {
			rotatingUserId = '';
		}
	}

	async function submitAddUser(e: SubmitEvent) {
		e.preventDefault();
		addingUser = true;
		try {
			await api.addServerUser(userSrvId, {
				name: userName.trim() || 'Клиент',
				maxWorkers: Number(userWorkers)
			});
			userDlg?.close();
			app.notify(`Пользователь «${userName.trim()}» добавлен`);
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка добавления пользователя');
		} finally {
			addingUser = false;
		}
	}

	async function showUserLink(srv: InstanceView, uid: string, uname: string) {
		try {
			const res = await api.serverUserLink(srv.id, uid);
			activeLinkTitle = `${srv.name} · ${uname}`;
			activeLinkPrimaryLabel = srv.engine === 'qwdtt' ? 'qWDTT' : 'MRTT';
			activeLink = res.link;
			activeLinkQR = res.qrDataUrl ?? '';
			activeIosLink = res.iosLink ?? '';
			activeIosLinkLabel = res.iosLinkLabel || 'WDTT';
			activeIosLinkQR = res.iosQrDataUrl ?? '';
			activeLinkFormat = 'primary';
			linkCopied = false;
			linkDlg?.showModal();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка генерации ссылки');
		}
	}

	async function copyLink() {
		const ok = await copyText(displayedLink, linkDlg);
		if (ok) {
			linkCopied = true;
			app.notify('Ссылка скопирована');
			if (copyResetTimer) clearTimeout(copyResetTimer);
			copyResetTimer = setTimeout(() => {
				linkCopied = false;
			}, 2000);
		} else {
			app.notify('Не удалось скопировать — выделите текст вручную');
		}
	}
</script>

<div class="flex flex-col gap-4">
	<div class="kl-toolbar-c">
		<div class="kl-summary-chips kl-summary-strip">
			<span class="kl-summary-chip">
				<span class="kl-status-dot" class:up={upServers > 0}></span>
				<span>Работают</span>
				<strong class="tabular">{upServers} из {servers.length}</strong>
			</span>
			<span class="kl-summary-chip">
				<span>Пользователей</span>
				<strong class="tabular">{totalUsers}</strong>
			</span>
			{#if primaryHost && primaryHost !== '—'}
				<span class="kl-summary-chip">
					<span>Внешний хост</span>
					<button type="button" class="kl-copy-inline kl-sensitive-host font-semibold" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(primaryHost)}>{primaryHost}</button>
				</span>
			{/if}
		</div>
		<button type="button" class="kl-btn kl-btn-primary" onclick={openAdd}>
			+ Создать сервер
		</button>
	</div>

	{#if loading}
		<div class="kl-card p-5 text-[14px]" style="color: var(--text-muted);">Загрузка…</div>
	{:else if servers.length === 0}
		<div class="kl-card p-5 text-[14px]" style="color: var(--text-muted);">
			Серверов пока нет. Создайте сервер на роутере и поделитесь ссылкой или QR-кодом с другими устройствами.
		</div>
	{:else}
		{#each servers as s (s.id)}
			{@const dtlsPort = Number(s.config?.udpPort ?? 56000)}
			{@const qMode = normalizeQwdttMode(s.config?.mode)}
			{@const directPort = typeof s.config?.directPort === 'number' && s.config.directPort < 0 ? 0 : Number(s.config?.directPort || dtlsPort + 2)}
			{@const rawPort = Number(s.config?.rawPort || dtlsPort + 3)}
			{@const coreReady = isCoreInstalled(s.engine)}
			{@const srvPres = s.runtime.state === 'up' ? presence[s.id] : undefined}
			{@const extHost = String(s.config?.externalHost ?? '').trim()}
			{@const srvSubnet = String(s.config?.subnet ?? '').trim()}
			{@const portsLabel =
				s.engine === 'qwdtt'
					? qMode === 'dual'
						? `:${dtlsPort}${directPort > 0 ? ` / :${directPort}` : ''} / :${rawPort}`
						: qMode === 'wg'
							? `:${dtlsPort}${directPort > 0 ? ` / :${directPort}` : ''}`
							: `:${dtlsPort} / :${rawPort}`
					: `:${dtlsPort}${Number(s.config?.bindPort ?? dtlsPort) !== dtlsPort ? ` / :${s.config?.bindPort}` : ''}`}
			{@const policyText = `${s.config?.accessMode === 'internet' ? 'Только интернет' : 'Полный доступ'}${s.config?.routingPolicy ? ` · Политика «${policyLabel(String(s.config.routingPolicy))}»` : ''}`}
			{@const exp = Boolean(expandedServers[s.id])}

			<article class="kl-card">
				<div class="px-4 py-3 flex flex-col md:flex-row md:items-center justify-between gap-2.5 md:gap-4">
					<div class="space-y-1 min-w-0">
						<div class="flex items-start justify-between gap-2">
							<div class="flex flex-wrap items-center gap-2 min-w-0">
								<span
									class="kl-status-dot"
									class:up={s.runtime.state === 'up'}
									class:err={s.runtime.state === 'error'}
									class:warn={s.runtime.state === 'starting'}
									title={s.runtime.state}
								></span>
								<h2 class="text-[15px] font-semibold m-0 leading-none truncate">{s.name}</h2>
								<span class="kl-badge">{s.engine === 'qwdtt' ? `qWDTT · ${modeBadgeLabel(qMode)}` : 'MRTT'}</span>
							</div>
							<input
								type="checkbox"
								switch
								class="kl-hub-only-mobile"
								checked={s.enabled}
								disabled={!coreReady && !s.enabled}
								onchange={() => toggleStartStop(s)}
								aria-label="Переключить {s.name}"
							/>
						</div>

						<div class="pl-4 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px]" style="color: var(--text-faint);">
							{#if extHost && extHost !== primaryHost}
								<button type="button" class="kl-copy-inline kl-sensitive-host" onclick={() => void copyInline(extHost)}>{extHost}</button>
								<span aria-hidden="true">·</span>
							{/if}
							{#if srvSubnet}
								<span>Подсеть: <button type="button" class="kl-copy-inline" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(srvSubnet)}>{srvSubnet}</button></span>
								<span aria-hidden="true">·</span>
							{/if}
							<span>Порты: <span class="tabular" style="color: var(--text);">{portsLabel}</span></span>
							<span aria-hidden="true">·</span>
							<span style="color: var(--text-muted);">{policyText}</span>
							{#if s.accountIds?.length}
								<span aria-hidden="true">·</span>
								<span>{s.accountIds.map(accLabel).join(', ')}</span>
							{/if}
						</div>
					</div>

					<!-- Desktop header actions -->
					<div class="kl-hub-only-desktop flex items-center gap-0.5 shrink-0">
						<button type="button" class="kl-icon-btn" title="Лог" aria-label="Логи {s.name}" onclick={() => openLogs(s)}>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" /></svg>
						</button>
						<button
							type="button"
							class="kl-icon-btn"
							disabled={!coreReady}
							title={coreReady ? 'Перезапустить' : `Установите ядро ${s.engine.toUpperCase()}`}
							aria-label="Перезапустить {s.name}"
							onclick={() => api.restartInstance(s.id).then(load).catch((e) => { app.notifyError(e instanceof APIError ? e.message : 'Ошибка перезапуска'); void load(); })}
						>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" /></svg>
						</button>
						<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Изменить {s.name}" onclick={() => openEdit(s)}>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
						</button>
						<details class="kl-more-menu">
							<summary title="Ещё действия" aria-label="Ещё действия {s.name}">
								<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
							</summary>
							<div class="kl-more-menu-pop">
								<button type="button" class="kl-more-menu-item is-danger" onclick={() => api.deleteInstance(s.id).then(load)}>Удалить сервер</button>
							</div>
						</details>
						<input
							type="checkbox"
							switch
							class="ml-1.5"
							checked={s.enabled}
							disabled={!coreReady && !s.enabled}
							title={!coreReady && !s.enabled ? `Ядро ${s.engine.toUpperCase()} не установлено — установите в «Настройки → Компоненты»` : `Переключить ${s.name}`}
							onchange={() => toggleStartStop(s)}
							aria-label="Переключить {s.name}"
						/>
					</div>

					<!-- Mobile header actions -->
					<div class="kl-hub-only-mobile kl-mob-actions">
						<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openLogs(s)}>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" /></svg>
							Лог
						</button>
						<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openEdit(s)}>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
							Изменить
						</button>
						<button
							type="button"
							class="kl-btn kl-btn-sm kl-btn-icon-only"
							disabled={!coreReady}
							title="Перезапустить"
							onclick={() => api.restartInstance(s.id).then(load).catch((e) => { app.notifyError(e instanceof APIError ? e.message : 'Ошибка перезапуска'); void load(); })}
						>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" /></svg>
						</button>
						<details class="kl-more-menu">
							<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Удалить сервер">
								<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
							</summary>
							<div class="kl-more-menu-pop">
								<button type="button" class="kl-more-menu-item is-danger" onclick={() => api.deleteInstance(s.id).then(load)}>Удалить сервер</button>
							</div>
						</details>
					</div>
				</div>

				{#if !coreReady}
					<div class="px-4 py-2 border-t text-[12.5px] flex items-center justify-between gap-2 flex-wrap" style="background: var(--warn-soft); color: var(--warn); border-color: var(--border);">
						<span>Ядро <strong class="uppercase">{s.engine}</strong> не установлено — запуск сервера недоступен.</span>
						<a href="/settings?tab=components" class="underline font-semibold" style="color: var(--warn);">Установить в Компонентах →</a>
					</div>
				{/if}

				{#if s.runtime.lastError}
					<div class="px-4 py-2 text-[12.5px] border-t" style="background: var(--err-soft); color: var(--err); border-color: var(--border);">
						Ошибка: {s.runtime.lastError}
					</div>
				{/if}

				<div
					class="kl-acc-bar"
					role="button"
					tabindex="0"
					onclick={() => (expandedServers[s.id] = !expandedServers[s.id])}
					onkeydown={(e) => {
						if (e.key === 'Enter' || e.key === ' ') {
							e.preventDefault();
							expandedServers[s.id] = !expandedServers[s.id];
						}
					}}
				>
					<span class="inline-flex items-center gap-2 font-medium flex-wrap">
						<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="transform: rotate({exp ? '0' : '-90'}deg); transition: transform 150ms">
							<polyline points="6 9 12 15 18 9" />
						</svg>
						<span>Пользователи ({s.users?.length ?? 0})</span>
						{#if srvPres?.supported && srvPres.onlineUsers > 0}
							<span style="color: var(--ok);">· {srvPres.onlineUsers} в сети</span>
						{/if}
					</span>
					<button
						type="button"
						class="kl-btn kl-btn-sm"
						onclick={(e) => {
							e.stopPropagation();
							openAddUser(s);
						}}
					>
						+ Пользователь
					</button>
				</div>

				{#if exp}
					{#if s.users && s.users.length > 0}
						<div class="kl-col-head-bar kl-cols-vk-users">
							<div>Пользователь</div>
							<div class="text-center">Потоки и трафик</div>
							<div class="text-right">Управление</div>
						</div>

						{#each s.users as u (u.id)}
							{@const up = srvPres?.supported ? srvPres.users?.[u.id] : undefined}
							{@const uOnline = Boolean(srvPres?.supported && u.enabled && up?.online)}
							{@const hasUserTraffic = Boolean(up && (up.downBytes > 0 || up.upBytes > 0))}

							<!-- Desktop user row -->
							<div class="kl-entity-row kl-cols-vk-users kl-hub-only-desktop">
								<div class="space-y-0.5 min-w-0">
									<div class="flex items-center gap-2">
										<span
											class="kl-status-dot"
											class:up={uOnline}
											title={uOnline ? `В сети (устройств: ${up?.activeDevices ?? 1})` : !u.enabled ? 'Отключён' : 'Не в сети'}
										></span>
										<strong class="text-[14px] font-semibold truncate" style={!u.enabled ? 'opacity: 0.45; text-decoration: line-through;' : ''}>{u.name}</strong>
									</div>
								</div>

								<div class="text-[12px] text-center space-y-0.5">
									<div class="tabular" style="color: {uOnline ? 'var(--text)' : 'var(--text-faint)'};">{u.maxWorkers} пот.</div>
									{#if hasUserTraffic && up}
										<div class="tabular" style="color: var(--text-faint);">↓ {formatTraffic(up.downBytes)} · ↑ {formatTraffic(up.upBytes)}</div>
									{/if}
								</div>

								<div class="flex items-center gap-0.5 justify-end">
									<button type="button" class="kl-icon-btn" title="QR-код и ссылка" aria-label="QR-код и ссылка {u.name}" onclick={() => showUserLink(s, u.id, u.name)}>
										<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7" /><rect x="14" y="3" width="7" height="7" /><rect x="3" y="14" width="7" height="7" /><path d="M14 14h3v3h-3zM19 19h2v2h-2zM14 20h2" /></svg>
									</button>
									<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Изменить {u.name}" onclick={() => openEditUser(s, u)}>
										<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
									</button>
									<details class="kl-more-menu">
										<summary title="Ещё действия" aria-label="Ещё действия {u.name}">
											<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
										</summary>
										<div class="kl-more-menu-pop">
											<button type="button" class="kl-more-menu-item" disabled={rotatingUserId === u.id} onclick={() => rotateUserKey(s, u)}>Перевыпустить ключ</button>
											<button type="button" class="kl-more-menu-item is-danger" onclick={() => api.deleteServerUser(s.id, u.id).then(load)}>Удалить</button>
										</div>
									</details>
									<input type="checkbox" switch class="ml-1.5" checked={u.enabled} title={u.enabled ? `Отключить ${u.name}` : `Включить ${u.name}`} onchange={() => toggleUserEnabled(s, u)} aria-label="Переключить {u.name}" />
								</div>
							</div>

							<!-- Mobile user row -->
							<div class="px-4 py-3 space-y-2 border-t kl-hub-only-mobile" style="border-color: var(--border);">
								<div class="flex items-start justify-between gap-2">
									<div class="space-y-0.5 min-w-0">
										<div class="flex items-center gap-2">
											<span class="kl-status-dot" class:up={uOnline}></span>
											<strong class="text-[14px] font-semibold truncate" style={!u.enabled ? 'opacity: 0.45; text-decoration: line-through;' : ''}>{u.name}</strong>
											<span class="text-[12px]" style="color: {uOnline ? 'var(--ok)' : 'var(--text-faint)'};">{uOnline ? 'В сети' : !u.enabled ? 'Отключён' : 'Не в сети'}</span>
										</div>
										<div class="pl-4 text-[12px] tabular" style="color: var(--text-muted);">
											{u.maxWorkers} пот.{hasUserTraffic && up ? ` · ↓ ${formatTraffic(up.downBytes)} · ↑ ${formatTraffic(up.upBytes)}` : ''}
										</div>
									</div>
									<input type="checkbox" switch checked={u.enabled} onchange={() => toggleUserEnabled(s, u)} aria-label="Переключить {u.name}" />
								</div>
								<div class="kl-mob-actions">
									<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => showUserLink(s, u.id, u.name)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7" /><rect x="14" y="3" width="7" height="7" /><rect x="3" y="14" width="7" height="7" /><path d="M14 14h3v3h-3zM19 19h2v2h-2zM14 20h2" /></svg>
										QR / Ссылка
									</button>
									<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openEditUser(s, u)}>
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
										Изменить
									</button>
									<details class="kl-more-menu">
										<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Ещё действия">
											<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
										</summary>
										<div class="kl-more-menu-pop">
											<button type="button" class="kl-more-menu-item" disabled={rotatingUserId === u.id} onclick={() => rotateUserKey(s, u)}>Перевыпустить ключ</button>
											<button type="button" class="kl-more-menu-item is-danger" onclick={() => api.deleteServerUser(s.id, u.id).then(load)}>Удалить</button>
										</div>
									</details>
								</div>
							</div>
						{/each}
					{:else}
						<div class="text-[12.5px] px-4 py-3 border-t" style="color: var(--text-muted); border-color: var(--border);">
							Пользователей пока нет — нажмите «+ Пользователь».
						</div>
					{/if}
				{/if}
			</article>
		{/each}
	{/if}
</div>

<!-- Add Server Modal (2 clean tabs matching Edit Server) -->
<dialog
	bind:this={addDlg}
	closedby="any"
	aria-labelledby="addSrvTitle"
	class="kl-dialog kl-dialog-top"
	onclick={(e) => { if (e.target === addDlg) addDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="addSrvTitle" class="text-[16px] font-bold m-0">Создать сервер</h2>
		<button type="button" class="kl-icon-btn" onclick={() => addDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы создания сервера">
		<button type="button" role="tab" class="kl-tab" aria-selected={addTab === 'main'} onclick={() => (addTab = 'main')}>Основные</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={addTab === 'net'} onclick={() => (addTab = 'net')}>Сеть и порты</button>
	</div>
	<form onsubmit={createServer} class="kl-dialog-form">
		<div class="kl-dialog-body">
		{#if addTab === 'main'}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Общее и доступ</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					<div class="flex flex-col gap-1.5">
						<label for="srvName" class="kl-label">Имя сервера</label>
						<input id="srvName" class="kl-input" type="text" bind:value={srvName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvEng" class="kl-label">Движок</label>
							<InfoTip text="MRTT — поддерживает выдачу доступа клиентам без их аккаунта VK/MAX (клиенты MRTT / Rawline). qWDTT / WDTT — режимы Dual (RAW + WireGuard), RAW и WireGuard (совместим с qWDTT, YPtun и vk-turn-proxy-ios)." />
						</div>
						<select
							id="srvEng"
							name="srvEng"
							class="kl-select"
							bind:value={srvEngine}
							onchange={() => applySuggestion(srvEngine, true)}
						>
							<option value="qwdtt">qWDTT / WDTT</option>
							<option value="mrtt">MRTT</option>
						</select>
					</div>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvAccessMode" class="kl-label">Доступ клиентов</label>
							<InfoTip text="«Полный доступ» — интернет и ваша домашняя сеть; «Только интернет» — без доступа к домашней сети и настройкам роутера." />
						</div>
						<select id="srvAccessMode" name="srvAccessMode" class="kl-select" bind:value={srvAccessMode}>
							<option value="full">Полный доступ</option>
							<option value="internet">Только интернет</option>
						</select>
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvRoutingPolicy" class="kl-label">Политика маршрутизации</label>
							<InfoTip text="Направляет трафик подключённых клиентов через выбранную политику роутера (например, через sing-box или другой туннель)." />
						</div>
						<select id="srvRoutingPolicy" name="srvRoutingPolicy" class="kl-select" bind:value={srvRoutingPolicy}>
							<option value="">По умолчанию</option>
							{#each policies as p}
								<option value={p.id}>{p.description ? `${p.description} (${p.id})` : p.id}</option>
							{/each}
						</select>
					</div>
				</div>
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Адрес и {srvEngine === 'mrtt' ? 'аккаунты' : 'VK-звонок'}</span>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="srvHost" class="kl-label">Внешний хост (IP или KeenDNS / Netcraze)</label>
						<InfoTip text="Адрес роутера, который подставляется в ссылки подключения клиентов." />
					</div>
					<div class="flex gap-2">
						<input id="srvHost" class="kl-input mono flex-1" type="text" placeholder="109.106.138.237 или home.keenetic.pro" bind:value={srvHost} required />
						<button
							type="button"
							class="kl-btn whitespace-nowrap"
							disabled={detectingHost}
							onclick={() => detectExternalHost('add')}
						>
							{detectingHost ? 'Поиск…' : 'Определить IP'}
						</button>
					</div>
					{#if hostInfo && hostInfo.candidates?.length > 0}
						<div class="flex flex-wrap gap-1.5 mt-0.5">
							{#each hostInfo.candidates as cand}
								<button
									type="button"
									class="kl-btn kl-btn-sm mono"
									style={srvHost === cand.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
									onclick={() => (srvHost = cand.value)}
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

				{#if srvEngine === 'mrtt' && accounts.length > 0}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<span class="kl-label">Пул аккаунтов VK / MAX</span>
							<InfoTip text="Аккаунты, через которые сервер выдаёт доступ к звонкам клиентам без их собственного аккаунта." />
						</div>
						<div class="flex flex-wrap gap-2">
							{#each accounts as a}
								<label
									class="text-[13px] flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border cursor-pointer"
									style="border-color: var(--border-strong); background: var(--bg-input);"
									title={a.id}
								>
									<input type="checkbox" checked={srvAccIds.includes(a.id)} onchange={() => toggleAcc(a.id)} />
									{a.label}
								</label>
							{/each}
						</div>
					</div>
				{:else if srvEngine === 'qwdtt'}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvVkHash" class="kl-label">VK-хеш звонка (опц.)</label>
							<InfoTip text="Постоянная ссылка звонка VK для добавления в клиентские ссылки подключения." />
						</div>
						<input id="srvVkHash" class="kl-input mono" type="text" placeholder="vk.ru/call/join/..." bind:value={srvDefaultVkHash} />
					</div>
				{/if}
			</div>
		{:else}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Порты и подсеть</span>
					<span class="kl-mini-pill kl-mini-pill-ok">
						{srvEngine === 'mrtt' ? 'UDP + TCP' : `${modeBadgeLabel(srvMode)} активен`}
					</span>
				</div>

				{#if srvEngine === 'qwdtt'}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvQwdttMode" class="kl-label">Режим работы</label>
							<InfoTip text="RAW + WireGuard (Dual) работает на одном OpkgTun: мобильный клиент использует быстрый RAW и при необходимости переключается на WG; совместим с iOS (YPtun, vk-turn-proxy-ios)." />
						</div>
						<select id="srvQwdttMode" class="kl-select" bind:value={srvMode}>
							<option value="dual">RAW + WireGuard (Dual, рекомендуется)</option>
							<option value="raw">Только RAW (минимум RAM, без WG)</option>
							<option value="wg">Только WireGuard (DTLS + Direct)</option>
						</select>
					</div>

					<div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row whitespace-nowrap">
								<span class="kl-active-dot"></span>
								<label for="srvUdp" class="kl-label">DTLS</label>
								<InfoTip text="Основной UDP-порт сервера (WG-over-DTLS, ping/diag)." />
							</div>
							<input
								id="srvUdp"
								class="kl-input mono kl-port-active mt-auto"
								type="number"
								min="1"
								max="65532"
								bind:value={srvUdp}
								oninput={() => {
									if (!srvWgPortCustomized) srvWgPort = Math.min(65535, Number(srvUdp) + 1);
									if (!srvDirectPortCustomized) srvDirectPort = Math.min(65535, Number(srvUdp) + 2);
									if (!srvRawPortCustomized) srvRawPort = Math.min(65535, Number(srvUdp) + 3);
								}}
								required
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={srvMode === 'raw'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if srvMode !== 'raw'}<span class="kl-active-dot"></span>{/if}
								<label for="srvWgPort" class="kl-label">WG</label>
								<InfoTip text="Внутренний loopback-порт WireGuard (127.0.0.1, закрыт снаружи и в LAN). В режиме RAW не используется и не открывается." />
							</div>
							<input
								id="srvWgPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={srvMode !== 'raw'}
								type="number"
								min="1"
								max="65535"
								bind:value={srvWgPort}
								oninput={() => (srvWgPortCustomized = true)}
								disabled={srvMode === 'raw'}
								required={srvMode !== 'raw'}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={srvMode === 'raw'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if srvMode !== 'raw' && Number(srvDirectPort) > 0}<span class="kl-active-dot"></span>{/if}
								<label for="srvDirectPort" class="kl-label">Direct</label>
								<InfoTip text="Прямой UDP-порт WireGuard без DTLS (-notls; ниже задержка и CPU). Укажите 0, чтобы отключить Direct." />
							</div>
							<input
								id="srvDirectPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={srvMode !== 'raw' && Number(srvDirectPort) > 0}
								type="number"
								min="0"
								max="65535"
								bind:value={srvDirectPort}
								oninput={() => (srvDirectPortCustomized = true)}
								disabled={srvMode === 'raw'}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={srvMode === 'wg'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if srvMode !== 'wg'}<span class="kl-active-dot"></span>{/if}
								<label for="srvRawPort" class="kl-label">RAW</label>
								<InfoTip text="UDP-порт RAW-IP туннеля без WireGuard (обычно DTLS + 3). В режиме WG не используется." />
							</div>
							<input
								id="srvRawPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={srvMode !== 'wg'}
								type="number"
								min="1"
								max="65535"
								bind:value={srvRawPort}
								oninput={() => (srvRawPortCustomized = true)}
								disabled={srvMode === 'wg'}
								required={srvMode !== 'wg'}
							/>
						</div>
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="srvSubnet" class="kl-label">Подсеть (CIDR)</label>
							<InfoTip text="Внутренняя подсеть туннеля для клиентов сервера." />
						</div>
						<input id="srvSubnet" class="kl-input mono" type="text" bind:value={srvSubnet} required />
					</div>
				{:else}
					<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<span class="kl-active-dot"></span>
								<label for="srvUdp" class="kl-label">Порт UDP</label>
								<InfoTip text="Основной UDP-порт сервера MRTT для туннельного трафика." />
							</div>
							<input id="srvUdp" class="kl-input mono kl-port-active" type="number" min="1" max="65535" bind:value={srvUdp} required />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="srvBind" class="kl-label">Порт TCP</label>
								<InfoTip text="TCP-порт для выдачи ключей клиентам. Может совпадать с UDP-портом." />
							</div>
							<input id="srvBind" class="kl-input mono" type="number" min="0" max="65535" bind:value={srvBind} />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="srvSubnet" class="kl-label">Подсеть (CIDR)</label>
								<InfoTip text="Внутренняя подсеть туннеля для клиентов сервера." />
							</div>
							<input id="srvSubnet" class="kl-input mono" type="text" bind:value={srvSubnet} required />
						</div>
					</div>
				{/if}
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">DNS для клиентов</span>
					{#if dnsInfo?.opkgDnsOverride}
						<span class="kl-mini-pill kl-mini-pill-ok">opkg dns-override</span>
					{/if}
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="srvDnsMode" class="kl-label">Режим DNS</label>
						<InfoTip text="«Роутер» направляет DNS-запросы в домашний DNS роутера (включая SmartDNS / AdGuard Home на Bridge0). «Свой DNS» позволяет задать любой IP или IP:порт (например 192.168.1.1:5353). «Без перехвата» отключает редирект порта 53." />
					</div>
					<select id="srvDnsMode" class="kl-select" bind:value={srvDnsMode}>
						<option value="auto">Роутер (как домашние устройства)</option>
						<option value="custom">Свой DNS-сервер (IP или IP:порт)</option>
						<option value="passthrough">Без перехвата (DNS клиента)</option>
					</select>
				</div>
				{#if srvDnsMode === 'auto'}
					<span class="kl-hint">
						Запросы порта 53 направляются на {dnsInfo?.bridgeIp ? `${dnsInfo.bridgeIp}:53 (Bridge0)` : 'шлюз роутера'}{dnsInfo?.opkgDnsOverride ? ' — совместимо со SmartDNS / AdGuard Home в Entware' : ''}.
					</span>
				{:else if srvDnsMode === 'custom'}
					<div class="flex flex-col gap-1.5">
						<label for="srvDnsAddr" class="kl-label">Адрес DNS (IPv4 или IPv4:порт)</label>
						<input id="srvDnsAddr" class="kl-input mono" type="text" placeholder="192.168.1.1:5353 или 1.1.1.1" bind:value={srvDns} required />
						<div class="flex flex-wrap gap-1.5 mt-0.5">
							{#each dnsQuickChips as chip}
								<button
									type="button"
									class="kl-btn kl-btn-sm mono"
									style={srvDns.trim() === chip.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
									onclick={() => (srvDns = chip.value)}
								>{chip.label}</button>
							{/each}
						</div>
					</div>
					<label class="flex items-center gap-2 text-[13px] cursor-pointer">
						<input type="checkbox" bind:checked={srvDnsIntercept} />
						<span>Перехватывать DNS клиентов (порт 53 → выбранный DNS)</span>
					</label>
				{:else}
					<div class="flex flex-col gap-1.5">
						<label for="srvDnsPass" class="kl-label">DNS в профиле клиента (опц.)</label>
						<input id="srvDnsPass" class="kl-input mono" type="text" placeholder="1.1.1.1" bind:value={srvDns} />
						<span class="kl-hint">Перехват порта 53 на роутере отключён — клиент использует свой или указанный DNS напрямую.</span>
					</div>
				{/if}
			</div>
		{/if}

		</div>

		<div class="kl-dialog-footer">
			<span class="mono text-[12px]" style="color: var(--text-faint);">
				{loadingSuggest ? 'подбор портов…' : addAdvPreview}
			</span>
			<div class="flex gap-2 ml-auto">
				<button type="button" class="kl-btn" onclick={() => addDlg?.close()}>Отмена</button>
				<button type="submit" class="kl-btn kl-btn-primary" disabled={creating}>{creating ? 'Создание…' : 'Создать сервер'}</button>
			</div>
		</div>
	</form>
</dialog>

<!-- Edit Server Modal (2 clean tabs) -->
<dialog
	bind:this={editDlg}
	closedby="any"
	aria-labelledby="editSrvTitle"
	class="kl-dialog kl-dialog-top"
	onclick={(e) => { if (e.target === editDlg) editDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2">
			<h2 id="editSrvTitle" class="text-[16px] font-bold m-0">Редактировать сервер</h2>
			<span class="kl-badge {editEngine === 'qwdtt' ? 'kl-badge-teal' : 'kl-badge-blue'} uppercase">{editEngine}</span>
		</div>
		<button type="button" class="kl-icon-btn" onclick={() => editDlg?.close()} aria-label="Закрыть">✕</button>
	</div>

	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы редактирования сервера">
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'main'} onclick={() => (editTab = 'main')}>
			Основные
		</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'net'} onclick={() => (editTab = 'net')}>
			Сеть и порты
		</button>
	</div>

	<form onsubmit={saveEdit} class="kl-dialog-form">
		<div class="kl-dialog-body">
		{#if editTab === 'main'}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Общее и доступ</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editSrvName" class="kl-label">Имя сервера</label>
						</div>
						<input id="editSrvName" class="kl-input" type="text" bind:value={editName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editSrvAccessMode" class="kl-label">Доступ клиентов</label>
							<InfoTip text="«Полный доступ» — интернет и ваша домашняя сеть; «Только интернет» — без доступа к домашней сети и настройкам роутера." />
						</div>
						<select id="editSrvAccessMode" name="editSrvAccessMode" class="kl-select" bind:value={editAccessMode}>
							<option value="full">Полный доступ</option>
							<option value="internet">Только интернет</option>
						</select>
					</div>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editSrvRoutingPolicy" class="kl-label">Политика маршрутизации</label>
						<InfoTip text="Направляет трафик подключённых клиентов через выбранную политику роутера (например, через sing-box или другой туннель)." />
					</div>
					<select id="editSrvRoutingPolicy" name="editSrvRoutingPolicy" class="kl-select" bind:value={editRoutingPolicy}>
						<option value="">По умолчанию</option>
						{#each policies as p}
							<option value={p.id}>{p.description ? `${p.description} (${p.id})` : p.id}</option>
						{/each}
					</select>
				</div>
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Адрес и {editEngine === 'mrtt' ? 'аккаунты' : 'VK-звонок'}</span>
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editSrvHost" class="kl-label">Внешний хост</label>
						<InfoTip text="Белый IP или домен KeenDNS / Netcraze, на который подключаются клиенты." />
					</div>
					<div class="flex gap-2">
						<input id="editSrvHost" class="kl-input mono flex-1 min-w-0" type="text" bind:value={editHost} required />
						<button
							type="button"
							class="kl-btn kl-btn-sm whitespace-nowrap"
							disabled={detectingHost}
							onclick={() => detectExternalHost('edit')}
						>
							{detectingHost ? 'Поиск…' : 'Определить IP'}
						</button>
					</div>
					{#if hostInfo && hostInfo.candidates?.length > 0}
						<div class="flex flex-wrap gap-1.5 mt-0.5">
							{#each hostInfo.candidates as cand}
								<button
									type="button"
									class="kl-btn kl-btn-sm mono"
									style={editHost === cand.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
									onclick={() => (editHost = cand.value)}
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

				{#if editEngine === 'mrtt' && accounts.length > 0}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<span class="kl-label">Пул аккаунтов VK / MAX</span>
							<InfoTip text="Аккаунты для Server-Binding — клиенты смогут подключаться без собственного аккаунта VK." />
						</div>
						<div class="flex flex-wrap gap-2">
							{#each accounts as a}
								<label
									class="text-[13px] flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border cursor-pointer"
									style="border-color: var(--border-strong); background: var(--bg-input);"
									title={a.id}
								>
									<input type="checkbox" checked={editAccIds.includes(a.id)} onchange={() => toggleEditAcc(a.id)} />
									{a.label}
								</label>
							{/each}
						</div>
					</div>
				{:else if editEngine === 'qwdtt'}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editSrvVkHash" class="kl-label">VK-хеш звонка (опц.)</label>
							<InfoTip text="Постоянная ссылка звонка VK для добавления в клиентские ссылки подключения." />
						</div>
						<input id="editSrvVkHash" class="kl-input mono" type="text" placeholder="vk.ru/call/join/..." bind:value={editDefaultVkHash} />
					</div>
				{/if}
			</div>
		{:else}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Порты и подсеть</span>
					<span class="kl-mini-pill kl-mini-pill-ok">
						{editEngine === 'mrtt' ? 'UDP + TCP' : `${modeBadgeLabel(editMode)} активен`}
					</span>
				</div>

				{#if editEngine === 'qwdtt'}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editQwdttMode" class="kl-label">Режим работы</label>
							<InfoTip text="RAW + WireGuard (Dual) работает на одном OpkgTun и одной подсети — клиенты могут переключаться между RAW и WG без смены ссылки." />
						</div>
						<select id="editQwdttMode" class="kl-select" bind:value={editMode}>
							<option value="dual">RAW + WireGuard (Dual, рекомендуется)</option>
							<option value="raw">Только RAW (минимум RAM, без WG)</option>
							<option value="wg">Только WireGuard (DTLS + Direct)</option>
						</select>
					</div>

					<div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row whitespace-nowrap">
								<span class="kl-active-dot"></span>
								<label for="editSrvUdp" class="kl-label">DTLS</label>
								<InfoTip text="Основной UDP-порт сервера (WG-over-DTLS и диагностика)." />
							</div>
							<input id="editSrvUdp" class="kl-input mono kl-port-active mt-auto" type="number" min="1" max="65532" bind:value={editUdp} required />
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editMode === 'raw'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editMode !== 'raw'}<span class="kl-active-dot"></span>{/if}
								<label for="editSrvWgPort" class="kl-label">WG</label>
								<InfoTip text="Внутренний loopback-порт WireGuard (127.0.0.1, закрыт снаружи). В режиме RAW не используется." />
							</div>
							<input
								id="editSrvWgPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={editMode !== 'raw'}
								type="number"
								min="1"
								max="65535"
								bind:value={editWgPort}
								disabled={editMode === 'raw'}
								required={editMode !== 'raw'}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editMode === 'raw'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editMode !== 'raw' && Number(editDirectPort) > 0}<span class="kl-active-dot"></span>{/if}
								<label for="editSrvDirectPort" class="kl-label">Direct</label>
								<InfoTip text="Прямой UDP-порт WireGuard без DTLS (-notls). Укажите 0, чтобы отключить." />
							</div>
							<input
								id="editSrvDirectPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={editMode !== 'raw' && Number(editDirectPort) > 0}
								type="number"
								min="0"
								max="65535"
								bind:value={editDirectPort}
								disabled={editMode === 'raw'}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editMode === 'wg'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editMode !== 'wg'}<span class="kl-active-dot"></span>{/if}
								<label for="editSrvRawPort" class="kl-label">RAW</label>
								<InfoTip text="UDP-порт RAW-IP туннеля (обычно DTLS + 3). В режиме WG не используется." />
							</div>
							<input
								id="editSrvRawPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={editMode !== 'wg'}
								type="number"
								min="1"
								max="65535"
								bind:value={editRawPort}
								disabled={editMode === 'wg'}
								required={editMode !== 'wg'}
							/>
						</div>
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editSrvSubnet" class="kl-label">Подсеть (CIDR)</label>
							<InfoTip text="Внутренняя подсеть туннеля для клиентов сервера." />
						</div>
						<input id="editSrvSubnet" class="kl-input mono" type="text" bind:value={editSubnet} required />
					</div>
				{:else}
					<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<span class="kl-active-dot"></span>
								<label for="editSrvUdp" class="kl-label">Порт UDP</label>
								<InfoTip text="Основной UDP-порт сервера MRTT для туннельного трафика." />
							</div>
							<input id="editSrvUdp" class="kl-input mono kl-port-active" type="number" min="1" max="65535" bind:value={editUdp} required />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="editSrvBind" class="kl-label">Порт TCP</label>
								<InfoTip text="TCP-порт для выдачи ключей клиентам. Может совпадать с UDP-портом." />
							</div>
							<input id="editSrvBind" class="kl-input mono" type="number" min="0" max="65535" bind:value={editBind} />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="editSrvSubnet" class="kl-label">Подсеть (CIDR)</label>
								<InfoTip text="Внутренняя подсеть туннеля для клиентов сервера." />
							</div>
							<input id="editSrvSubnet" class="kl-input mono" type="text" bind:value={editSubnet} required />
						</div>
					</div>
				{/if}
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">DNS для клиентов</span>
					{#if dnsInfo?.opkgDnsOverride}
						<span class="kl-mini-pill kl-mini-pill-ok">opkg dns-override</span>
					{/if}
				</div>
				<div class="flex flex-col gap-1.5">
					<div class="kl-label-row">
						<label for="editSrvDnsMode" class="kl-label">Режим DNS</label>
						<InfoTip text="«Роутер» направляет DNS-запросы в домашний DNS роутера (включая SmartDNS / AdGuard Home на Bridge0). «Свой DNS» позволяет задать любой IP или IP:порт (например 192.168.1.1:5353). «Без перехвата» отключает редирект порта 53." />
					</div>
					<select id="editSrvDnsMode" class="kl-select" bind:value={editDnsMode}>
						<option value="auto">Роутер (как домашние устройства)</option>
						<option value="custom">Свой DNS-сервер (IP или IP:порт)</option>
						<option value="passthrough">Без перехвата (DNS клиента)</option>
					</select>
				</div>
				{#if editDnsMode === 'auto'}
					<span class="kl-hint">
						Запросы порта 53 направляются на {dnsInfo?.bridgeIp ? `${dnsInfo.bridgeIp}:53 (Bridge0)` : 'шлюз роутера'}{dnsInfo?.opkgDnsOverride ? ' — совместимо со SmartDNS / AdGuard Home в Entware' : ''}.
					</span>
				{:else if editDnsMode === 'custom'}
					<div class="flex flex-col gap-1.5">
						<label for="editSrvDnsAddr" class="kl-label">Адрес DNS (IPv4 или IPv4:порт)</label>
						<input id="editSrvDnsAddr" class="kl-input mono" type="text" placeholder="192.168.1.1:5353 или 1.1.1.1" bind:value={editDns} required />
						<div class="flex flex-wrap gap-1.5 mt-0.5">
							{#each dnsQuickChips as chip}
								<button
									type="button"
									class="kl-btn kl-btn-sm mono"
									style={editDns.trim() === chip.value ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
									onclick={() => (editDns = chip.value)}
								>{chip.label}</button>
							{/each}
						</div>
					</div>
					<label class="flex items-center gap-2 text-[13px] cursor-pointer">
						<input type="checkbox" bind:checked={editDnsIntercept} />
						<span>Перехватывать DNS клиентов (порт 53 → выбранный DNS)</span>
					</label>
				{:else}
					<div class="flex flex-col gap-1.5">
						<label for="editSrvDnsPass" class="kl-label">DNS в профиле клиента (опц.)</label>
						<input id="editSrvDnsPass" class="kl-input mono" type="text" placeholder="1.1.1.1" bind:value={editDns} />
						<span class="kl-hint">Перехват порта 53 на роутере отключён — клиент использует свой или указанный DNS напрямую.</span>
					</div>
				{/if}
			</div>
		{/if}

		</div>

		<div class="kl-dialog-footer">
			<span class="kl-hint">Запущенный сервер перезапустится после сохранения.</span>
			<div class="flex gap-2 ml-auto">
				<button type="button" class="kl-btn" onclick={() => editDlg?.close()}>Отмена</button>
				<button type="submit" class="kl-btn kl-btn-primary" disabled={savingEdit}>
					{savingEdit ? 'Сохранение…' : 'Сохранить'}
				</button>
			</div>
		</div>
	</form>
</dialog>

<!-- Add User Modal -->
<dialog
	bind:this={userDlg}
	closedby="any"
	aria-labelledby="addUserTitle"
	class="kl-dialog"
	style="width: min(440px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === userDlg) userDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="addUserTitle" class="text-[16px] font-bold m-0">Новый пользователь: {userSrvName}</h2>
		<button type="button" class="kl-icon-btn" onclick={() => userDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<form onsubmit={submitAddUser} class="p-5 flex flex-col gap-3.5">
		<div class="flex flex-col gap-1.5">
			<label for="uName" class="kl-label">Имя пользователя / устройства</label>
			<input id="uName" class="kl-input" type="text" bind:value={userName} required />
		</div>
		<div class="flex flex-col gap-1.5">
			<label for="uWorkers" class="kl-label">Лимит потоков клиента (кратно 9)</label>
			<div class="flex gap-1.5 items-center flex-wrap">
				<input id="uWorkers" class="kl-input mono w-20" type="number" min="9" max="72" step="9" bind:value={userWorkers} />
				{#each WORKER_PRESETS as n}
					<button
						type="button"
						class="kl-btn kl-btn-sm mono"
						style={userWorkers === n ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
						onclick={() => (userWorkers = n)}
					>{n}</button>
				{/each}
			</div>
			<span class="kl-hint">
				{userSrvEngine === 'mrtt'
					? 'Для MRTT это жёсткий лимит сервера при выдаче TURN (клиент не сможет превысить).'
					: 'Для qWDTT это значение по умолчанию, зашиваемое в ссылку подключения.'}
			</span>
		</div>
		<div class="flex justify-end gap-2 pt-2 border-t" style="border-color: var(--border);">
			<button type="button" class="kl-btn" onclick={() => userDlg?.close()}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={addingUser}>
				{addingUser ? 'Добавление…' : 'Добавить'}
			</button>
		</div>
	</form>
</dialog>

<!-- Edit User Modal -->
<dialog
	bind:this={editUserDlg}
	closedby="any"
	aria-labelledby="editUserTitle"
	class="kl-dialog"
	style="width: min(440px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === editUserDlg) editUserDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="editUserTitle" class="text-[16px] font-bold m-0">Редактировать пользователя: {editUserSrvName}</h2>
		<button type="button" class="kl-icon-btn" onclick={() => editUserDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<form onsubmit={submitEditUser} class="p-5 flex flex-col gap-3.5">
		<div class="flex flex-col gap-1.5">
			<label for="euName" class="kl-label">Имя пользователя / устройства</label>
			<input id="euName" class="kl-input" type="text" bind:value={editUserName} required />
		</div>
		<div class="flex flex-col gap-1.5">
			<label for="euWorkers" class="kl-label">Лимит потоков клиента (кратно 9)</label>
			<div class="flex gap-1.5 items-center flex-wrap">
				<input id="euWorkers" class="kl-input mono w-20" type="number" min="9" max="72" step="9" bind:value={editUserWorkers} />
				{#each WORKER_PRESETS as n}
					<button
						type="button"
						class="kl-btn kl-btn-sm mono"
						style={editUserWorkers === n ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
						onclick={() => (editUserWorkers = n)}
					>{n}</button>
				{/each}
			</div>
			<span class="kl-hint">
				{editUserSrvEngine === 'mrtt'
					? 'Для MRTT это жёсткий лимит сервера при выдаче TURN (клиент не сможет превысить).'
					: 'Для qWDTT это значение по умолчанию, зашиваемое в ссылку подключения.'}
			</span>
		</div>
		<div class="flex justify-end gap-2 pt-2 border-t" style="border-color: var(--border);">
			<button type="button" class="kl-btn" onclick={() => editUserDlg?.close()}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={savingUser}>
				{savingUser ? 'Сохранение…' : 'Сохранить'}
			</button>
		</div>
	</form>
</dialog>

<!-- Link & QR Modal -->
<dialog
	bind:this={linkDlg}
	closedby="any"
	aria-labelledby="linkDlgTitle"
	class="kl-dialog"
	style="width: min(500px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === linkDlg) linkDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="linkDlgTitle" class="text-[16px] font-bold m-0">Ссылка: {activeLinkTitle}</h2>
		<button type="button" class="kl-icon-btn" onclick={() => linkDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<div class="p-5 flex flex-col gap-3.5">
		{#if activeIosLink}
			<div class="flex gap-1.5 p-1 rounded-lg border" style="background: var(--bg-subpanel); border-color: var(--border);">
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-1"
					style={activeLinkFormat === 'primary' ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent-border);' : 'background: transparent; border-color: transparent;'}
					onclick={() => { activeLinkFormat = 'primary'; linkCopied = false; }}
				>{activeLinkPrimaryLabel}</button>
				<button
					type="button"
					class="kl-btn kl-btn-sm flex-1"
					style={activeLinkFormat === 'ios' ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent-border);' : 'background: transparent; border-color: transparent;'}
					onclick={() => { activeLinkFormat = 'ios'; linkCopied = false; }}
				>{activeIosLinkLabel}</button>
			</div>
		{/if}
		{#if displayedLinkQR}
			<div class="flex flex-col items-center gap-2">
				<div class="p-3 rounded-lg bg-white border" style="border-color: var(--border);">
					<img src={displayedLinkQR} alt="QR-код ссылки подключения" class="w-[220px] h-[220px] block" style="image-rendering: pixelated;" />
				</div>
				<span class="kl-hint">Отсканируйте камерой в клиентском приложении</span>
			</div>
		{/if}
		<textarea
			readonly
			rows="3"
			class="kl-input mono break-all resize-none"
			value={displayedLink}
			onclick={(e) => (e.currentTarget as HTMLTextAreaElement).select()}
		></textarea>
		<div class="flex justify-end gap-2">
			<button type="button" class="kl-btn" onclick={() => linkDlg?.close()}>Закрыть</button>
			<button type="button" class="kl-btn kl-btn-primary" onclick={copyLink}>
				{linkCopied ? 'Скопировано ✓' : 'Скопировать ссылку'}
			</button>
		</div>
	</div>
</dialog>

<!-- Unified Live Log Modal (PID shown here!) -->
<dialog
	bind:this={logDlg}
	closedby="any"
	onclose={() => (logInstId = '')}
	aria-labelledby="srvLogTitle"
	class="kl-dialog"
	style="width: min(680px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === logDlg) logDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2.5 min-w-0">
			<span class="kl-status-dot" class:up={logState === 'up'} class:err={logState === 'error'}></span>
			<h2 id="srvLogTitle" class="text-[16px] font-bold m-0 truncate">Живой лог: {logTitle}</h2>
			{#if logPid}
				<span class="kl-badge mono">pid {logPid}</span>
			{/if}
		</div>
		<button type="button" class="kl-icon-btn" onclick={() => logDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<div class="p-0">
		<pre
			bind:this={logPreEl}
			class="mono text-[13px] leading-relaxed p-4 overflow-auto max-h-[380px] m-0 whitespace-pre-wrap break-all"
			style="background: var(--bg-code); color: var(--text-muted);"
		>{logLines.length ? logLines.join('\n') : 'Лог пока пуст — запустите сервер, чтобы увидеть вывод процесса в реальном времени.'}</pre>
	</div>
	<div class="px-5 py-3 border-t flex items-center justify-between gap-2" style="background: var(--surface-2); border-color: var(--border);">
		<div class="flex items-center gap-2">
			<button type="button" class="kl-btn kl-btn-sm" onclick={refreshLogModal}>Обновить</button>
			<button type="button" class="kl-btn kl-btn-sm" onclick={() => (logLines = [])}>Очистить</button>
			<button type="button" class="kl-btn kl-btn-sm" onclick={copyLog}>Копировать</button>
		</div>
		<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={() => logDlg?.close()}>Закрыть</button>
	</div>
</dialog>
