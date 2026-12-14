<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { api, APIError, type AuthMode, type DecodedLink, type InstanceView } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { vkTurn } from '$lib/vkturn.svelte';
	import { copyText } from '$lib/clipboard';
	import InfoTip from '$lib/components/InfoTip.svelte';

	const WORKER_PRESETS = [9, 18, 27, 36];

	const clients = $derived(vkTurn.clients);
	const accounts = $derived(vkTurn.accounts);
	const policies = $derived(vkTurn.policies);
	const loading = $derived(!vkTurn.loaded && vkTurn.loading);

	function archDefaultWorkers(): number {
		return app.getComponent('vk-turn')?.summary?.counts?.defaultWorkers ?? 27;
	}

	function isCoreInstalled(engine: string): boolean {
		const cores = app.getComponent('vk-turn')?.cores;
		if (!cores || cores.length === 0) return true;
		const found = cores.find((c) => c.engine === engine);
		return found ? found.installed : true;
	}

	async function copyInline(val: string) {
		if (!val || val === '—') return;
		const ok = await copyText(val);
		if (ok) app.notifySuccess(`Скопировано: ${val}`);
	}

	function clientTuning(c: InstanceView): string {
		const workers = Number(c.config?.workers ?? archDefaultWorkers());
		const transport = String(c.config?.turnTransport ?? 'udp').toUpperCase();
		const obfsRaw = String(c.config?.obfs ?? '');
		const obfsLabel = obfsRaw === 'video' ? 'видео' : obfsRaw === 'unified' ? 'универс.' : 'аудио';
		return `${workers} пот. · ${transport} · ${obfsLabel}`;
	}

	function policyLabel(id: string): string {
		const found = policies.find((p) => p.id === id);
		return found?.description?.trim() || id;
	}

	// 2-Step Add Client Wizard
	let addDlg: HTMLDialogElement | undefined;
	let addStep = $state<1 | 2>(1);
	let addTab = $state<EditTab>('main');
	let rawLink = $state('');
	let decoded = $state<DecodedLink | null>(null);
	let decodeErr = $state('');
	let decoding = $state(false);
	let cliName = $state('');
	let cliHost = $state('');
	let cliPort = $state(56000);
	let cliPass = $state('');
	let cliShowPass = $state(false);
	let cliBindPort = $state(56002);
	let cliWorkers = $state(27);
	let cliTransport = $state<'udp' | 'tcp'>('udp');
	let cliObfs = $state<'audio' | 'video' | 'unified'>('unified');
	let cliQwdttMode = $state<'raw' | 'wg'>('raw');
	let cliNoTls = $state(true);
	let cliDtlsPort = $state(0);
	let cliDirectPort = $state(0);
	let cliNativeSrtp = $state('');
	let cliGoDns = $state('yandex');
	let cliRawPortExplicit = $state(true);
	let cliAuthMode = $state<AuthMode>('vk_teams');
	let selectedAccId = $state('');
	let cliExposeInNdms = $state(true);
	let selectedPolicies = $state<string[]>([]);
	let creating = $state(false);
	let testingTeams = $state(false);
	let teamsTestMsg = $state('');
	let teamsTestOk = $state<boolean | null>(null);

	type EditTab = 'main' | 'server' | 'tuning';
	let editDlg: HTMLDialogElement | undefined;
	let editTab = $state<EditTab>('main');
	let editId = $state('');
	let editEngine = $state('mrtt');
	let editName = $state('');
	let editHost = $state('');
	let editPort = $state(56000);
	let editPass = $state('');
	let editShowPass = $state(false);
	let editBindPort = $state(56002);
	let editQwdttMode = $state<'raw' | 'wg'>('raw');
	let editNoTls = $state(false);
	let editDtlsPort = $state(0);
	let editDirectPort = $state(0);
	let editReplacedSA = $state<Record<string, unknown> | null>(null);
	let editNewLink = $state('');
	let editDecodingLink = $state(false);
	let editWorkers = $state(27);
	let editTransport = $state<'udp' | 'tcp'>('udp');
	let editObfs = $state<'audio' | 'video' | 'unified'>('audio');
	let editNativeSrtp = $state('');
	let editGoDns = $state('yandex');
	let editRawPortExplicit = $state(true);
	let editDeviceId = $state('');
	let editAuthMode = $state<AuthMode>('server_binding');
	let editHasSA = $state(false);
	let editAccId = $state('');
	let editExposeInNdms = $state(true);
	let editPolicies = $state<string[]>([]);
	let savingEdit = $state(false);

	// Unified Live Log Modal (SSE + tail + PID in header)
	let logDlg: HTMLDialogElement | undefined;
	let logInstId = $state('');
	let logTitle = $state('');
	let logPid = $state<number | undefined>(undefined);
	let logState = $state('');
	let logLines = $state<string[]>([]);
	let logPreEl: HTMLPreElement | undefined;
	let unsubLogSSE: (() => void) | null = null;

	const onlineCount = $derived(clients.filter((c) => c.runtime.state === 'up').length);
	const totalWorkers = $derived(
		clients.reduce((sum, c) => sum + (c.enabled ? Number(c.config?.workers ?? archDefaultWorkers()) : 0), 0)
	);
	const vkTeamsCount = $derived(clients.filter((c) => c.authMode === 'vk_teams').length);

	$effect(() => {
		if (!selectedAccId && accounts.length > 0) {
			selectedAccId = accounts[0].id;
		}
	});

	$effect(() => {
		if (!logInstId) return;
		const cur = clients.find((c) => c.id === logInstId);
		if (cur) {
			logPid = cur.runtime.pid;
			logState = cur.runtime.state;
		}
	});

	async function load() {
		await vkTurn.refreshInstances();
	}

	onMount(() => {
		cliWorkers = archDefaultWorkers();
		void vkTurn.ensureLoaded();
		unsubLogSSE = app.onSSE('log.line', (raw) => {
			const msg = raw as { instanceId?: string; ts?: string; line?: string } | null;
			if (!msg || !logInstId || msg.instanceId !== logInstId) return;
			logLines = [...logLines, `${msg.ts ?? ''} ${msg.line ?? ''}`].slice(-300);
			void tick().then(() => {
				if (logPreEl) logPreEl.scrollTop = logPreEl.scrollHeight;
			});
		});
		const onDocClick = (e: MouseEvent) => {
			const target = e.target as HTMLElement | null;
			document.querySelectorAll('details.kl-more-menu[open]').forEach((el) => {
				if (!target || !el.contains(target) || target.closest('.kl-more-menu-item')) {
					el.removeAttribute('open');
				}
			});
		};
		if (typeof document !== 'undefined') {
			document.addEventListener('click', onDocClick);
		}
		return () => {
			if (typeof document !== 'undefined') {
				document.removeEventListener('click', onDocClick);
			}
		};
	});

	onDestroy(() => {
		unsubLogSSE?.();
		unsubLogSSE = null;
	});

	function openAdd() {
		addStep = 1;
		addTab = 'main';
		rawLink = '';
		decoded = null;
		decodeErr = '';
		cliName = '';
		cliHost = '';
		cliPort = 56000;
		cliPass = '';
		cliShowPass = false;
		cliBindPort = 56002;
		cliWorkers = archDefaultWorkers();
		cliTransport = 'udp';
		cliObfs = 'unified';
		cliQwdttMode = 'raw';
		cliNoTls = true;
		cliDtlsPort = 0;
		cliDirectPort = 0;
		cliNativeSrtp = '';
		cliGoDns = 'yandex';
		cliRawPortExplicit = true;
		cliExposeInNdms = true;
		selectedPolicies = [];
		teamsTestMsg = '';
		teamsTestOk = null;
		addDlg?.showModal();
	}

	async function runVKTeamsTest() {
		testingTeams = true;
		teamsTestMsg = '';
		teamsTestOk = null;
		try {
			const res = await api.testVKTeams();
			teamsTestOk = res.ok;
			teamsTestMsg = res.ok
				? 'VK Teams доступен'
				: res.error || 'VK Teams недоступен';
		} catch (e) {
			teamsTestOk = false;
			teamsTestMsg = e instanceof APIError ? e.message : 'Ошибка проверки VK Teams';
		} finally {
			testingTeams = false;
		}
	}

	async function handleDecode(autoAdvance = true) {
		decoded = null;
		decodeErr = '';
		const val = rawLink.trim();
		if (!val) return;
		decoding = true;
		try {
			const res = await api.decodeLink(val);
			decoded = res;
			const sc = res.suggestedClientConf ?? {};
			if (res.name) {
				cliName = res.name;
			} else {
				const prefix = `client-${res.engine}`;
				const existing = new Set(clients.map((c) => c.name.toLowerCase()));
				let n = 1;
				while (existing.has(`${prefix}-${n}`)) n++;
				cliName = `${prefix}-${n}`;
			}
			cliHost = String(sc.host ?? res.host ?? '');
			cliPort = Number(sc.peerPort ?? res.peerPort ?? 56000);
			cliPass = String(sc.password ?? '');
			cliShowPass = false;
			const saObj = sc.sa as Record<string, unknown> | undefined;
			cliBindPort = Number(saObj?.bindPort ?? 56002);
			const suggestedW = Number(sc.workers ?? 0);
			cliWorkers = suggestedW > 0 ? suggestedW : archDefaultWorkers();
			cliTransport = sc.turnTransport === 'tcp' ? 'tcp' : 'udp';
			if (res.engine === 'qwdtt') {
				cliObfs = sc.obfs === 'audio' || sc.obfs === 'video' ? sc.obfs : 'unified';
				cliQwdttMode = sc.mode === 'wg' ? 'wg' : 'raw';
				cliNoTls = Boolean(sc.noTls);
				cliDtlsPort = Number(sc.dtlsPort ?? 0);
				cliDirectPort = Number(sc.directPort ?? 0);
				if (cliQwdttMode === 'wg' && !sc.rawPortExplicit) {
					cliPort = Number(sc.dtlsPort || 56000) + 3;
				}
			} else {
				cliObfs = sc.obfs === 'video' ? 'video' : 'audio';
				cliQwdttMode = 'raw';
				cliNoTls = false;
				cliDtlsPort = 0;
				cliDirectPort = 0;
			}
			cliNativeSrtp = String(sc.nativeSrtp ?? '');
			cliGoDns = String(sc.goDns ?? 'yandex');
			cliRawPortExplicit = res.engine !== 'qwdtt' || Boolean(sc.rawPortExplicit);
			if (res.hasServerBinding) {
				cliAuthMode = 'server_binding';
			} else if (accounts.length === 0) {
				cliAuthMode = 'vk_teams';
			} else {
				cliAuthMode = res.suggestedAuthMode;
			}
			if (autoAdvance) {
				addTab = 'main';
				addStep = 2;
			}
		} catch (e) {
			decodeErr = e instanceof APIError ? e.message : 'Не удалось разобрать ссылку';
		} finally {
			decoding = false;
		}
	}

	function togglePolicy(id: string) {
		selectedPolicies = selectedPolicies.includes(id)
			? selectedPolicies.filter((p) => p !== id)
			: [...selectedPolicies, id];
	}

	function toggleEditPolicy(id: string) {
		editPolicies = editPolicies.includes(id)
			? editPolicies.filter((p) => p !== id)
			: [...editPolicies, id];
	}

	async function createClient(e: SubmitEvent) {
		e.preventDefault();
		if (!decoded) return;
		creating = true;
		try {
			const coreReady = isCoreInstalled(decoded.engine);
			const cfg: Record<string, unknown> = {
				...decoded.suggestedClientConf,
				host: cliHost.trim(),
				peerPort: Number(cliPort),
				password: cliPass,
				workers: Number(cliWorkers),
				turnTransport: cliTransport,
				obfs: cliObfs
			};
			if (decoded.engine === 'qwdtt') {
				cfg.mode = cliQwdttMode;
				cfg.noTls = cliQwdttMode === 'wg' ? cliNoTls : false;
				cfg.goDns = cliGoDns;
				cfg.rawPortExplicit = cliRawPortExplicit;
				if (cliDtlsPort > 0) cfg.dtlsPort = Number(cliDtlsPort);
				if (cliDirectPort > 0) cfg.directPort = Number(cliDirectPort);
			}
			if (decoded.engine === 'mrtt') {
				cfg.nativeSrtp = cliNativeSrtp;
			}
			if (decoded.engine === 'mrtt' && decoded.hasServerBinding && cfg.sa && typeof cfg.sa === 'object') {
				cfg.sa = { ...(cfg.sa as Record<string, unknown>), bindPort: Number(cliBindPort) };
			}
			await api.createInstance({
				name: cliName.trim() || decoded.name || 'client',
				role: 'client',
				engine: decoded.engine,
				enabled: coreReady,
				ifaceMode: 'rawtun',
				exposeInNdms: cliExposeInNdms,
				policies: cliExposeInNdms ? selectedPolicies : [],
				authMode: cliAuthMode,
				accountIds: cliAuthMode === 'local_account' && selectedAccId ? [selectedAccId] : [],
				config: cfg
			});
			addDlg?.close();
			if (coreReady) {
				app.notifySuccess('Клиент создан');
			} else {
				app.notify(
					`Клиент создан (отключён — установите ядро ${decoded.engine.toUpperCase()} в «Настройки → Компоненты»)`,
					'warn'
				);
			}
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка создания клиента');
		} finally {
			creating = false;
		}
	}

	function openEdit(c: InstanceView) {
		const cfg = c.config ?? {};
		const sa = cfg.sa as Record<string, unknown> | undefined;
		editTab = 'main';
		editId = c.id;
		editEngine = c.engine;
		editName = c.name;
		editHost = String(cfg.host ?? '');
		editPort = Number(cfg.peerPort ?? (c.engine === 'qwdtt' ? 56003 : 56000));
		editPass = String(cfg.password ?? '');
		editShowPass = false;
		editBindPort = Number(sa?.bindPort ?? 56002);
		editQwdttMode = cfg.mode === 'wg' ? 'wg' : 'raw';
		editNoTls = Boolean(cfg.noTls);
		editDtlsPort = Number(cfg.dtlsPort ?? 0);
		editDirectPort = Number(cfg.directPort ?? 0);
		editReplacedSA = null;
		editNewLink = '';
		editWorkers = Number(cfg.workers ?? archDefaultWorkers());
		editTransport = cfg.turnTransport === 'tcp' ? 'tcp' : 'udp';
		editObfs =
			c.engine === 'qwdtt' && cfg.obfs === 'unified'
				? 'unified'
				: cfg.obfs === 'video'
					? 'video'
					: 'audio';
		editNativeSrtp = String(cfg.nativeSrtp ?? '');
		editGoDns = String(cfg.goDns ?? 'yandex');
		editRawPortExplicit = c.engine !== 'qwdtt' || cfg.rawPortExplicit !== false;
		editDeviceId = String(cfg.deviceId ?? '');
		editAuthMode = c.authMode;
		editHasSA = Boolean(sa);
		editAccId = c.accountIds?.[0] ?? accounts[0]?.id ?? '';
		editExposeInNdms = c.exposeInNdms !== false;
		editPolicies = [...(c.policies ?? [])];
		teamsTestMsg = '';
		teamsTestOk = null;
		editDlg?.showModal();
	}

	async function applyNewLinkInEdit() {
		const raw = editNewLink.trim();
		if (!raw) {
			app.notifyError('Вставьте новую ссылку подключения');
			return;
		}
		editDecodingLink = true;
		try {
			const res = await api.decodeLink(raw);
			if (res.engine !== editEngine) {
				app.notifyError(`Ссылка относится к движку ${res.engine.toUpperCase()}, а этот клиент — ${editEngine.toUpperCase()}`);
				return;
			}
			const sc = res.suggestedClientConf ?? {};
			editHost = String(sc.host ?? res.host ?? editHost);
			editPort = Number(sc.peerPort ?? res.peerPort ?? editPort);
			editPass = String(sc.password ?? editPass);
			if (editEngine === 'qwdtt') {
				editQwdttMode = sc.mode === 'wg' ? 'wg' : 'raw';
				editNoTls = Boolean(sc.noTls);
				editDtlsPort = Number(sc.dtlsPort ?? editDtlsPort);
				editDirectPort = Number(sc.directPort ?? editDirectPort);
				editRawPortExplicit = Boolean(sc.rawPortExplicit);
			}
			if (editEngine === 'mrtt' && sc.sa && typeof sc.sa === 'object') {
				const saObj = sc.sa as Record<string, unknown>;
				editReplacedSA = saObj;
				editHasSA = true;
				editBindPort = Number(saObj.bindPort ?? editBindPort);
			}
			editNewLink = '';
			app.notifySuccess('Параметры из ссылки подставлены — нажмите «Сохранить»');
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Не удалось разобрать ссылку');
		} finally {
			editDecodingLink = false;
		}
	}

	async function saveEdit(e: SubmitEvent) {
		e.preventDefault();
		savingEdit = true;
		try {
			const cfgPatch: Record<string, unknown> = {
				host: editHost.trim(),
				peerPort: Number(editPort),
				password: editPass,
				workers: Number(editWorkers),
				turnTransport: editTransport,
				obfs: editObfs,
				deviceId: editDeviceId.trim()
			};
			if (editEngine === 'qwdtt') {
				cfgPatch.mode = editQwdttMode;
				cfgPatch.noTls = editQwdttMode === 'wg' ? editNoTls : false;
				cfgPatch.goDns = editGoDns;
				cfgPatch.rawPortExplicit = editRawPortExplicit;
				if (editDtlsPort > 0) cfgPatch.dtlsPort = Number(editDtlsPort);
				if (editDirectPort > 0) cfgPatch.directPort = Number(editDirectPort);
			}
			if (editEngine === 'mrtt') {
				cfgPatch.nativeSrtp = editNativeSrtp;
			}
			if (editEngine === 'mrtt' && editHasSA) {
				cfgPatch.sa = editReplacedSA
					? { ...editReplacedSA, bindPort: Number(editBindPort) }
					: { bindPort: Number(editBindPort) };
			}
			await api.updateInstance(editId, {
				name: editName.trim(),
				exposeInNdms: editExposeInNdms,
				policies: editExposeInNdms ? editPolicies : [],
				authMode: editAuthMode,
				accountIds: editAuthMode === 'local_account' && editAccId ? [editAccId] : [],
				config: cfgPatch
			});
			editDlg?.close();
			app.notifySuccess('Настройки клиента обновлены');
			await load();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка сохранения клиента');
		} finally {
			savingEdit = false;
		}
	}

	async function toggleEnabled(c: InstanceView) {
		try {
			if (c.enabled) await api.stopInstance(c.id);
			else await api.startInstance(c.id);
			await load();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка переключения');
			await load();
		}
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

	async function openLogs(c: InstanceView) {
		logInstId = c.id;
		logTitle = `${c.name} (${c.engine.toUpperCase()})`;
		logPid = c.runtime.pid;
		logState = c.runtime.state;
		logDlg?.showModal();
		await refreshLogModal();
	}

	async function copyLog() {
		const ok = await copyText(logLines.join('\n'), logDlg);
		app.notify(ok ? 'Лог скопирован' : 'Не удалось скопировать лог');
	}

	async function removeClient(id: string) {
		try {
			await api.deleteInstance(id);
			app.notify('Клиент удалён');
			await load();
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка удаления');
		}
	}
</script>

<div class="flex flex-col gap-4">
	<div class="kl-toolbar-c">
		<div class="kl-summary-chips kl-summary-strip">
			<span class="kl-summary-chip">
				<span class="kl-status-dot" class:up={onlineCount > 0}></span>
				<span>Подключено</span>
				<strong class="tabular">{onlineCount} из {clients.length}</strong>
			</span>
		</div>
		<button type="button" class="kl-btn kl-btn-primary" onclick={openAdd}>
			+ Подключить по ссылке
		</button>
	</div>

	{#if loading}
		<div class="kl-card p-5 text-[14px]" style="color: var(--text-muted);">Загрузка…</div>
	{:else if clients.length === 0}
		<div class="kl-card p-5 text-[14px]" style="color: var(--text-muted);">
			Клиентов пока нет. Нажмите «+ Подключить по ссылке», чтобы вставить <span class="mono">mrtt://</span>, <span class="mono">qwdtt://</span> или <span class="mono">wdtt://</span>.
		</div>
	{:else}
		<div class="kl-card kl-hub-only-desktop">
			<div class="kl-col-head-bar kl-cols-vk-clients">
				<div>Туннель</div>
				<div>IP в туннеле</div>
				<div>Параметры</div>
				<div>Для устройств (Keenetic)</div>
				<div class="text-right">Управление</div>
			</div>
			{#each clients as c (c.id)}
				{@const coreReady = isCoreInstalled(c.engine)}
				{@const tuningStr = clientTuning(c)}
				{@const protoSub =
					c.engine === 'qwdtt'
						? c.config?.mode === 'wg'
							? c.config?.noTls
								? 'qWDTT · WG Direct'
								: 'qWDTT · WG DTLS'
							: 'qWDTT · RAW'
						: 'MRTT'}
				{@const hostStr = String(c.config?.host ?? '').trim()}
				{@const portVal =
					c.engine === 'qwdtt' && c.config?.mode === 'wg'
						? c.config?.noTls
							? Number(c.config?.directPort || c.config?.peerPort || 0)
							: Number(c.config?.dtlsPort || c.config?.peerPort || 0)
						: Number(c.config?.peerPort || 0)}
				{@const endpoint = hostStr ? (portVal > 0 ? `${hostStr}:${portVal}` : hostStr) : '—'}
				{@const isUp = c.runtime.state === 'up'}
				{@const tunStateText = !c.enabled ? 'Выключен' : c.runtime.ip ? c.runtime.ip : 'Подключение…'}
				{@const authName =
					c.authMode === 'server_binding'
						? 'Server-Binding'
						: c.authMode === 'vk_teams'
							? 'VK Teams'
							: c.accountIds?.length
								? `TURN Broker · ${c.accountIds.join(', ')}`
								: 'TURN Broker'}

				<div class="kl-entity-row kl-cols-vk-clients">
					<div class="space-y-0.5 min-w-0">
						<div class="flex items-center gap-2 min-w-0 flex-wrap">
							<span
								class="kl-status-dot"
								class:up={isUp}
								class:err={c.runtime.state === 'error'}
								class:warn={c.runtime.state === 'connecting' || c.runtime.state === 'starting'}
								title={c.runtime.state}
							></span>
							<strong class="text-[14px] font-semibold truncate">{c.name}</strong>
							<span class="kl-badge">{protoSub}</span>
						</div>
						<div class="pl-4 text-[12px]">
							{#if endpoint !== '—'}
								<button type="button" class="kl-copy-inline kl-sensitive-host" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(endpoint)}>{endpoint}</button>
							{:else}
								<span style="color: var(--text-faint);">—</span>
							{/if}
						</div>
					</div>

					<div class="text-[12px] space-y-0.5">
						{#if isUp && c.runtime.ip}
							<button type="button" class="kl-copy-inline" title="Нажмите, чтобы скопировать" onclick={() => void copyInline(c.runtime.ip ?? '')}>{c.runtime.ip}</button>
						{:else}
							<span style="color: var(--text-faint);">{tunStateText}</span>
						{/if}
					</div>

					<div class="text-[12px] space-y-0.5">
						<div style="color: var(--text);">{authName}</div>
						<div class="tabular" style="color: var(--text-faint);">{tuningStr}</div>
					</div>

					<div>
						{#if c.exposeInNdms === false}
							<span class="kl-badge">Не виден в Keenetic</span>
						{:else if c.policies?.length}
							<div class="flex flex-wrap gap-1">
								{#each c.policies as pol (pol)}
									<span class="kl-badge">Политика «{policyLabel(pol)}»</span>
								{/each}
							</div>
						{:else}
							<span class="kl-badge">Виден в Keenetic</span>
						{/if}
					</div>

					<div class="flex items-center gap-0.5 justify-end">
						<button type="button" class="kl-icon-btn" title="Лог" aria-label="Логи {c.name}" onclick={() => openLogs(c)}>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" /></svg>
						</button>
						<button
							type="button"
							class="kl-icon-btn"
							disabled={!coreReady}
							title={coreReady ? 'Перезапустить' : `Установите ядро ${c.engine.toUpperCase()}`}
							aria-label="Перезапустить {c.name}"
							onclick={() => api.restartInstance(c.id).then(load).catch((e) => { app.notifyError(e instanceof APIError ? e.message : 'Ошибка перезапуска'); void load(); })}
						>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" /></svg>
						</button>
						<button type="button" class="kl-icon-btn" title="Изменить" aria-label="Изменить {c.name}" onclick={() => openEdit(c)}>
							<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
						</button>
						<details class="kl-more-menu">
							<summary title="Ещё действия" aria-label="Ещё действия {c.name}">
								<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
							</summary>
							<div class="kl-more-menu-pop">
								<button type="button" class="kl-more-menu-item is-danger" onclick={() => removeClient(c.id)}>Удалить клиент</button>
							</div>
						</details>
						<input
							type="checkbox"
							switch
							class="ml-1.5"
							checked={c.enabled}
							disabled={!coreReady && !c.enabled}
							title={!coreReady && !c.enabled ? `Ядро ${c.engine.toUpperCase()} не установлено — установите в «Настройки → Компоненты»` : `Переключить ${c.name}`}
							onchange={() => toggleEnabled(c)}
							aria-label="Переключить {c.name}"
						/>
					</div>
				</div>

				{#if !coreReady}
					<div class="px-4 py-2 border-t text-[12.5px] flex items-center justify-between gap-2 flex-wrap" style="background: var(--warn-soft); color: var(--warn); border-color: var(--border);">
						<span>Ядро <strong class="uppercase">{c.engine}</strong> не установлено — включение недоступно.</span>
						<a href="/settings?tab=components" class="underline font-semibold" style="color: var(--warn);">Установить в Компонентах →</a>
					</div>
				{/if}

				{#if c.runtime.lastError}
					<div class="px-4 py-2 text-[12.5px] border-t" style="background: var(--err-soft); color: var(--err); border-color: var(--border);">
						{c.runtime.lastError}
					</div>
				{/if}
			{/each}
		</div>

		<!-- Mobile Clients Cards -->
		<div class="flex flex-col gap-3 kl-hub-only-mobile">
			{#each clients as c (c.id)}
				{@const coreReady = isCoreInstalled(c.engine)}
				{@const tuningStr = clientTuning(c)}
				{@const protoSub =
					c.engine === 'qwdtt'
						? c.config?.mode === 'wg'
							? c.config?.noTls
								? 'qWDTT · WG Direct'
								: 'qWDTT · WG DTLS'
							: 'qWDTT · RAW'
						: 'MRTT'}
				{@const hostStr = String(c.config?.host ?? '').trim()}
				{@const portVal =
					c.engine === 'qwdtt' && c.config?.mode === 'wg'
						? c.config?.noTls
							? Number(c.config?.directPort || c.config?.peerPort || 0)
							: Number(c.config?.dtlsPort || c.config?.peerPort || 0)
						: Number(c.config?.peerPort || 0)}
				{@const endpoint = hostStr ? (portVal > 0 ? `${hostStr}:${portVal}` : hostStr) : '—'}
				{@const isUp = c.runtime.state === 'up'}
				{@const tunStateText = !c.enabled ? 'Выключен' : c.runtime.ip ? c.runtime.ip : 'Подключение…'}
				{@const authName =
					c.authMode === 'server_binding'
						? 'Server-Binding'
						: c.authMode === 'vk_teams'
							? 'VK Teams'
							: c.accountIds?.length
								? `TURN Broker (${c.accountIds.join(', ')})`
								: 'TURN Broker'}

				<div class="kl-card px-4 py-3 space-y-2.5">
					<div class="flex items-start justify-between gap-2">
						<div class="space-y-0.5 min-w-0">
							<div class="flex flex-wrap items-center gap-2">
								<span class="kl-status-dot" class:up={isUp} class:err={c.runtime.state === 'error'} class:warn={c.runtime.state === 'connecting' || c.runtime.state === 'starting'}></span>
								<strong class="text-[14px] font-semibold truncate">{c.name}</strong>
								<span class="kl-badge">{protoSub}</span>
							</div>
							<div class="pl-4 text-[12px] flex flex-wrap items-center gap-x-2 gap-y-0.5">
								{#if endpoint !== '—'}
									<button type="button" class="kl-copy-inline kl-sensitive-host" onclick={() => void copyInline(endpoint)}>{endpoint}</button>
									<span style="color: var(--text-faint);">·</span>
								{/if}
								{#if isUp && c.runtime.ip}
									<button type="button" class="kl-copy-inline" onclick={() => void copyInline(c.runtime.ip ?? '')}>{c.runtime.ip}</button>
								{:else}
									<span style="color: var(--text-faint);">{tunStateText}</span>
								{/if}
							</div>
						</div>
						<input
							type="checkbox"
							switch
							checked={c.enabled}
							disabled={!coreReady && !c.enabled}
							onchange={() => toggleEnabled(c)}
							aria-label="Переключить {c.name}"
						/>
					</div>

					<div class="pt-2 pl-4 space-y-1.5 text-[12px] border-t" style="border-color: var(--border);">
						<div class="tabular" style="color: var(--text-muted);">{authName} · {tuningStr}</div>
						<div class="flex items-center gap-2 flex-wrap">
							<span style="color: var(--text-faint);">Keenetic:</span>
							{#if c.exposeInNdms === false}
								<span class="kl-badge">Не виден в Keenetic</span>
							{:else if c.policies?.length}
								{#each c.policies as pol (pol)}
									<span class="kl-badge">Политика «{policyLabel(pol)}»</span>
								{/each}
							{:else}
								<span class="kl-badge">Виден в Keenetic</span>
							{/if}
						</div>
					</div>

					{#if !coreReady}
						<div class="text-[12px] pt-1" style="color: var(--warn);">
							Ядро <strong class="uppercase">{c.engine}</strong> не установлено — <a href="/settings?tab=components" class="underline font-semibold" style="color: var(--warn);">Установить →</a>
						</div>
					{/if}
					{#if c.runtime.lastError}
						<div class="text-[12px] pt-1" style="color: var(--err);">{c.runtime.lastError}</div>
					{/if}

					<div class="kl-mob-actions">
						<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openLogs(c)}>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5" /><line x1="12" y1="19" x2="20" y2="19" /></svg>
							Лог
						</button>
						<button type="button" class="kl-btn kl-btn-sm flex-1" onclick={() => openEdit(c)}>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" /></svg>
							Изменить
						</button>
						<button
							type="button"
							class="kl-btn kl-btn-sm kl-btn-icon-only"
							disabled={!coreReady}
							title="Перезапустить"
							onclick={() => api.restartInstance(c.id).then(load).catch((e) => { app.notifyError(e instanceof APIError ? e.message : 'Ошибка перезапуска'); void load(); })}
						>
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36" /><polyline points="21 3 21 9 15 9" /></svg>
						</button>
						<details class="kl-more-menu">
							<summary class="kl-btn kl-btn-sm kl-btn-icon-only" title="Удалить клиент">
								<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>
							</summary>
							<div class="kl-more-menu-pop">
								<button type="button" class="kl-more-menu-item is-danger" onclick={() => removeClient(c.id)}>Удалить клиент</button>
							</div>
						</details>
					</div>
				</div>
			{/each}
		</div>
	{/if}
</div>

<!-- 2-Step Add Client Wizard -->
<dialog
	bind:this={addDlg}
	closedby="any"
	aria-labelledby="addCliTitle"
	class="kl-dialog kl-dialog-top"
	onclick={(e) => { if (e.target === addDlg) addDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between" style="border-color: var(--border);">
		<h2 id="addCliTitle" class="text-[16px] font-bold m-0">Подключить клиент</h2>
		<button type="button" class="kl-icon-btn" onclick={() => addDlg?.close()} aria-label="Закрыть">✕</button>
	</div>

	<div class="kl-stepper" aria-label="Шаги подключения">
		<span class="kl-step" class:is-active={addStep === 1} class:is-done={addStep === 2}>
			<span class="kl-step-num">1</span>
			<span>Ссылка</span>
		</span>
		<span class="kl-step-line"></span>
		<span class="kl-step" class:is-active={addStep === 2}>
			<span class="kl-step-num">2</span>
			<span>Параметры</span>
		</span>
	</div>

	{#if addStep === 1}
		<div class="kl-dialog-scroll p-5 flex flex-col gap-3.5">
			<div class="flex flex-col gap-1.5">
				<label for="rawLink" class="kl-label">Ссылка подключения (<span class="mono">mrtt://</span>, <span class="mono">qwdtt://</span> или <span class="mono">wdtt://</span>)</label>
				<textarea
					id="rawLink"
					class="kl-input mono min-h-[86px]"
					placeholder="Вставьте ссылку подключения…"
					bind:value={rawLink}
					oninput={() => void handleDecode(true)}
					required
				></textarea>
				<span class="kl-hint">После вставки корректной ссылки мастер автоматически перейдёт к параметрам.</span>
			</div>

			{#if decodeErr}
				<div class="text-[13px] px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">{decodeErr}</div>
			{/if}

			<div class="flex justify-between items-center pt-2 border-t" style="border-color: var(--border);">
				<button type="button" class="kl-btn" onclick={() => addDlg?.close()}>Отмена</button>
				<button type="button" class="kl-btn kl-btn-primary" disabled={!rawLink.trim() || decoding} onclick={() => void handleDecode(true)}>
					{decoding ? 'Проверка…' : 'Далее →'}
				</button>
			</div>
		</div>
	{:else if decoded}
		<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы создания клиента">
			<button type="button" role="tab" class="kl-tab" aria-selected={addTab === 'main'} onclick={() => (addTab = 'main')}>Основные</button>
			<button type="button" role="tab" class="kl-tab" aria-selected={addTab === 'server'} onclick={() => (addTab = 'server')}>Сервер и порты</button>
			<button type="button" role="tab" class="kl-tab" aria-selected={addTab === 'tuning'} onclick={() => (addTab = 'tuning')}>Тюнинг</button>
		</div>

		<form onsubmit={createClient} class="kl-dialog-form">
			<div class="kl-dialog-body">
			{#if addTab === 'main'}
				<div
					class="px-3.5 py-2.5 rounded-lg border flex items-center justify-between gap-3 flex-wrap"
					style="background: var(--accent-soft); border-color: var(--accent-border);"
				>
					<div>
						<div class="font-semibold text-[14px] mono">{decoded.engine.toUpperCase()} · {cliHost || decoded.host}:{cliPort}</div>
						<div class="text-[13px]" style="color: var(--text-muted);">
							{decoded.hasServerBinding ? 'Поддерживает авторизацию ключом сервера' : 'Поддерживает VK Teams (без аккаунта) или ваш аккаунт VK/MAX'}
						</div>
					</div>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => (addStep = 1)}>Другая ссылка</button>
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Профиль</span>
					</div>
					<div class="flex flex-col gap-1.5">
						<label for="cliName" class="kl-label">Название туннеля</label>
						<input id="cliName" class="kl-input" type="text" bind:value={cliName} required />
					</div>

					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="cliAuthMode" class="kl-label">Вход в звонок VK</label>
							<InfoTip text={"Туннель работает поверх звонка VK:\n• Без аккаунта — гостевой VK Teams, звонок обновляется сам\n• Через аккаунт — ваш аккаунт VK или MAX"} />
						</div>
						<div class="flex gap-2">
							<select id="cliAuthMode" name="cliAuthMode" class="kl-select flex-1" bind:value={cliAuthMode}>
								{#if decoded.hasServerBinding}
									<option value="server_binding">Ключ сервера (без вашего аккаунта)</option>
								{/if}
								<option value="vk_teams">Без аккаунта (гостевой VK Teams)</option>
								<option value="local_account" disabled={accounts.length === 0}>
									Мой аккаунт VK / MAX{accounts.length === 0 ? ' (нет аккаунтов)' : ''}
								</option>
							</select>
							{#if cliAuthMode === 'vk_teams'}
								<button type="button" class="kl-btn whitespace-nowrap" disabled={testingTeams} onclick={runVKTeamsTest}>
									{testingTeams ? 'Проверка…' : 'Проверить'}
								</button>
							{/if}
						</div>
						{#if cliAuthMode === 'vk_teams'}
							<span class="kl-hint" style={teamsTestOk === true ? 'color: var(--ok);' : teamsTestOk === false ? 'color: var(--err);' : ''}>
								{teamsTestMsg || 'Гостевой звонок VK Teams — вход в аккаунт не требуется.'}
							</span>
						{/if}
					</div>

					{#if cliAuthMode === 'local_account'}
						<div class="flex flex-col gap-1.5">
							<label for="cliAcc" class="kl-label">Мой аккаунт VK / MAX</label>
							<select id="cliAcc" name="cliAcc" class="kl-select" bind:value={selectedAccId} required>
								{#each accounts as a}
									<option value={a.id}>{a.label} ({a.id}, {a.provider.toUpperCase()})</option>
								{/each}
							</select>
						</div>
					{/if}
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Для устройств (Keenetic)</span>
						<input type="checkbox" switch bind:checked={cliExposeInNdms} aria-label="Показывать в Keenetic" />
					</div>
					<span class="kl-hint">
						{cliExposeInNdms
							? 'Туннель виден в «Приоритетах подключений» Keenetic — его можно назначить устройствам.'
							: 'Туннель скрыт из меню Keenetic и используется только для внутренней маршрутизации.'}
					</span>
					{#if cliExposeInNdms && policies.length > 0}
						<div class="flex flex-wrap gap-2">
							{#each policies as p}
								<label title={p.id} class="text-[13px] flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border-strong); background: var(--bg-input);">
									<input type="checkbox" checked={selectedPolicies.includes(p.id)} onchange={() => togglePolicy(p.id)} />
									{p.description || p.id}
								</label>
							{/each}
						</div>
					{/if}
				</div>
			{:else if addTab === 'server'}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Подключение</span>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<label for="cliHost" class="kl-label">Адрес сервера</label>
							<input id="cliHost" class="kl-input mono" type="text" bind:value={cliHost} required />
						</div>
						<div class="flex flex-col gap-1.5">
							<label for="cliPass" class="kl-label">Пароль профиля</label>
							<div class="flex gap-1.5">
								<input id="cliPass" class="kl-input mono flex-1 min-w-0" type={cliShowPass ? 'text' : 'password'} bind:value={cliPass} required />
								<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only shrink-0" onclick={() => (cliShowPass = !cliShowPass)} title={cliShowPass ? 'Скрыть пароль' : 'Показать пароль'} aria-label={cliShowPass ? 'Скрыть пароль' : 'Показать пароль'}>
									{#if cliShowPass}
										<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"/><path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.526 13.526 0 0 0 2 12s3 7 10 7a9.74 9.74 0 0 0 5.39-1.61"/><line x1="2" x2="22" y1="2" y2="22"/></svg>
									{:else}
										<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
									{/if}
								</button>
							</div>
						</div>
					</div>
					{#if decoded.engine === 'qwdtt'}
						<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
							<div class="flex flex-col gap-1.5">
								<div class="kl-label-row">
									<label for="cliQwdttMode" class="kl-label">Режим работы</label>
									<InfoTip text="RAW быстрее и не запускает WireGuard. WireGuard совместим с классическими серверами qWDTT/WDTT." />
								</div>
								<select id="cliQwdttMode" class="kl-select" bind:value={cliQwdttMode}>
									<option value="raw">RAW (встроенный TUN)</option>
									<option value="wg">WireGuard (встроенный WG)</option>
								</select>
							</div>
							{#if cliQwdttMode === 'wg'}
								<div class="flex flex-col gap-1.5">
									<div class="kl-label-row">
										<label for="cliWgProto" class="kl-label">Транспорт WG</label>
										<InfoTip text="Direct (-notls) убирает двойное шифрование DTLS и экономит CPU; DTLS нужен для старых серверов без Direct-порта." />
									</div>
									<select
										id="cliWgProto"
										class="kl-select"
										value={cliNoTls ? 'direct' : 'dtls'}
										onchange={(e) => (cliNoTls = (e.currentTarget as HTMLSelectElement).value === 'direct')}
									>
										<option value="direct">Direct (без DTLS, быстрее)</option>
										<option value="dtls">DTLS (совместимость)</option>
									</select>
								</div>
							{/if}
						</div>
					{/if}
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Порты ({decoded.engine === 'mrtt' ? 'UDP / TCP' : 'UDP'})</span>
						<span class="kl-mini-pill kl-mini-pill-ok">
							{decoded.engine === 'mrtt'
								? 'UDP активен'
								: cliQwdttMode === 'wg'
									? cliNoTls
										? 'WG · Direct активен'
										: 'WG · DTLS активен'
									: 'RAW активен'}
						</span>
					</div>
					{#if decoded.engine === 'qwdtt'}
						<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
							<div class="flex flex-col gap-1.5" class:kl-field-dim={cliQwdttMode !== 'wg' || cliNoTls}>
								<div class="kl-label-row whitespace-nowrap">
									{#if cliQwdttMode === 'wg' && !cliNoTls}<span class="kl-active-dot"></span>{/if}
									<label for="cliDtls" class="kl-label">DTLS</label>
									<InfoTip text="Основной UDP-порт сервера для WG-over-DTLS." />
								</div>
								<input
									id="cliDtls"
									class="kl-input mono mt-auto"
									class:kl-port-active={cliQwdttMode === 'wg' && !cliNoTls}
									type="number"
									min="0"
									max="65535"
									bind:value={cliDtlsPort}
									required={cliQwdttMode === 'wg' && !cliNoTls}
								/>
							</div>
							<div class="flex flex-col gap-1.5" class:kl-field-dim={cliQwdttMode !== 'wg' || !cliNoTls}>
								<div class="kl-label-row whitespace-nowrap">
									{#if cliQwdttMode === 'wg' && cliNoTls}<span class="kl-active-dot"></span>{/if}
									<label for="cliDirect" class="kl-label">Direct</label>
									<InfoTip text="Прямой UDP-порт WireGuard без DTLS (-notls; обычно DTLS + 2)." />
								</div>
								<input
									id="cliDirect"
									class="kl-input mono mt-auto"
									class:kl-port-active={cliQwdttMode === 'wg' && cliNoTls}
									type="number"
									min="0"
									max="65535"
									bind:value={cliDirectPort}
									required={cliQwdttMode === 'wg' && cliNoTls}
								/>
							</div>
							<div class="flex flex-col gap-1.5" class:kl-field-dim={cliQwdttMode !== 'raw'}>
								<div class="kl-label-row whitespace-nowrap">
									{#if cliQwdttMode === 'raw'}<span class="kl-active-dot"></span>{/if}
									<label for="cliPort" class="kl-label">RAW</label>
									<InfoTip text="Рабочий UDP-порт RAW-туннеля (обычно DTLS + 3)." />
								</div>
								<input
									id="cliPort"
									class="kl-input mono mt-auto"
									class:kl-port-active={cliQwdttMode === 'raw'}
									type="number"
									min="1"
									max="65535"
									bind:value={cliPort}
									oninput={() => (cliRawPortExplicit = true)}
									required={cliQwdttMode === 'raw'}
								/>
							</div>
						</div>
						{#if cliQwdttMode === 'raw' && !cliRawPortExplicit}
							<div class="text-[12px] px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
								В ссылке не указан отдельный <span class="mono">&amp;raw=</span> порт — укажите RAW-порт сервера вручную или переключите режим на <strong>WireGuard</strong>.
							</div>
						{/if}
					{:else}
						<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
							<div class="flex flex-col gap-1.5">
								<div class="kl-label-row">
									<span class="kl-active-dot"></span>
									<label for="cliPort" class="kl-label">Порт сервера (UDP)</label>
									<InfoTip text="Основной UDP-порт сервера MRTT для туннельного трафика." />
								</div>
								<input id="cliPort" class="kl-input mono kl-port-active" type="number" min="1" max="65535" bind:value={cliPort} required />
							</div>
							{#if decoded.hasServerBinding}
								<div class="flex flex-col gap-1.5">
									<div class="kl-label-row">
										<label for="cliBindPort" class="kl-label">Порт привязки (TCP)</label>
										<InfoTip text="TCP-порт для выдачи ключей клиентам. Может совпадать с UDP-портом." />
									</div>
									<input id="cliBindPort" class="kl-input mono" type="number" min="1" max="65535" bind:value={cliBindPort} />
								</div>
							{/if}
						</div>
					{/if}
				</div>
			{:else}
				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Транспорт и маскировка</span>
					</div>
					<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="cliWorkers" class="kl-label">Потоки (-n)</label>
								<InfoTip text="Количество параллельных TURN-потоков (кратно 9). Больше — выше скорость и нагрузка на CPU." />
							</div>
							<input id="cliWorkers" class="kl-input mono" type="number" min="9" max="72" step="9" bind:value={cliWorkers} />
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="cliTransport" class="kl-label">Транспорт</label>
								<InfoTip text="UDP быстрее; выберите TCP, если провайдер блокирует UDP-трафик." />
							</div>
							<select id="cliTransport" class="kl-select" bind:value={cliTransport}>
								<option value="udp">UDP</option>
								<option value="tcp">TCP</option>
							</select>
						</div>
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="cliObfs" class="kl-label">Маскировка</label>
								<InfoTip text={decoded.engine === 'qwdtt' ? 'Имитация медиа-трафика звонка: микс (аудио + видео, рекомендуется), аудио или видео.' : 'Имитация медиа-трафика звонка: аудио (audio) или видео (video).'} />
							</div>
							<select id="cliObfs" class="kl-select" bind:value={cliObfs}>
								{#if decoded.engine === 'qwdtt'}
									<option value="unified">Микс (аудио + видео)</option>
								{/if}
								<option value="audio">Аудио</option>
								<option value="video">Видео</option>
							</select>
						</div>
					</div>
					<div class="flex gap-1.5 items-center flex-wrap">
						{#each WORKER_PRESETS as n}
							<button
								type="button"
								class="kl-btn kl-btn-sm mono"
								style={cliWorkers === n ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
								onclick={() => (cliWorkers = n)}
							>{n} пот.</button>
						{/each}
					</div>
				</div>

				<div class="kl-section">
					<div class="kl-section-head">
						<span class="kl-section-title">Дополнительно</span>
					</div>
					{#if decoded.engine === 'mrtt'}
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="cliNativeSrtp" class="kl-label">Режим SRTP</label>
								<InfoTip text="Маскировка под WebRTC-звонок. «Авто» попробует DTLS-SRTP и при ошибке переключится на обычный режим." />
							</div>
							<select id="cliNativeSrtp" class="kl-select" bind:value={cliNativeSrtp}>
								<option value="">По умолчанию (WRAP)</option>
								<option value="auto">Авто (DTLS → WRAP)</option>
								<option value="dtls">DTLS-SRTP (WebRTC)</option>
								<option value="wrap">WRAP-SRTP</option>
							</select>
						</div>
					{:else}
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="cliGoDns" class="kl-label">DNS для VK</label>
								<InfoTip text="DNS-сервер для поиска адресов VK." />
							</div>
							<select id="cliGoDns" class="kl-select mono" bind:value={cliGoDns}>
								<option value="yandex">yandex</option>
								<option value="cloudflare">cloudflare</option>
								<option value="google">google</option>
								<option value="doh-yandex">doh-yandex (DoH)</option>
								<option value="operator">operator (роутер)</option>
							</select>
						</div>
					{/if}
				</div>
			{/if}

			</div>

			<div class="kl-dialog-footer">
				<button type="button" class="kl-btn" onclick={() => (addStep = 1)}>← Назад</button>
				<button type="submit" class="kl-btn kl-btn-primary" disabled={creating}>
					{creating ? 'Подключение…' : 'Подключить'}
				</button>
			</div>
		</form>
	{/if}
</dialog>

<!-- Edit Client Modal (3 clean tabs) -->
<dialog
	bind:this={editDlg}
	closedby="any"
	aria-labelledby="editCliTitle"
	class="kl-dialog kl-dialog-top"
	onclick={(e) => { if (e.target === editDlg) editDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2">
			<h2 id="editCliTitle" class="text-[16px] font-bold m-0">Редактировать клиент</h2>
			<span class="kl-badge {editEngine === 'qwdtt' ? 'kl-badge-teal' : 'kl-badge-blue'} uppercase">{editEngine}</span>
		</div>
		<button type="button" class="kl-icon-btn" onclick={() => editDlg?.close()} aria-label="Закрыть">✕</button>
	</div>

	<div class="kl-tablist px-5 !mb-0" role="tablist" aria-label="Разделы редактирования клиента">
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'main'} onclick={() => (editTab = 'main')}>
			Основные
		</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'server'} onclick={() => (editTab = 'server')}>
			Сервер и ссылка
		</button>
		<button type="button" role="tab" class="kl-tab" aria-selected={editTab === 'tuning'} onclick={() => (editTab = 'tuning')}>
			Тюнинг
		</button>
	</div>

	<form onsubmit={saveEdit} class="kl-dialog-form">
		<div class="kl-dialog-body">
		{#if editTab === 'main'}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Профиль</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliName" class="kl-label">Название</label>
						</div>
						<input id="editCliName" class="kl-input" type="text" bind:value={editName} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliAuthMode" class="kl-label">Авторизация TURN</label>
							<InfoTip text="Источник учётных данных для подключения к VK TURN." />
						</div>
						<div class="flex gap-1.5">
							<select id="editCliAuthMode" name="editCliAuthMode" class="kl-select flex-1 min-w-0" bind:value={editAuthMode}>
								{#if editHasSA || editAuthMode === 'server_binding'}
									<option value="server_binding">Ключ сервера</option>
								{/if}
								<option value="vk_teams">VK Teams (анонимно)</option>
								<option value="local_account" disabled={accounts.length === 0}>
									Мой аккаунт VK / MAX{accounts.length === 0 ? ' (нет)' : ''}
								</option>
							</select>
							{#if editAuthMode === 'vk_teams'}
								<button type="button" class="kl-btn kl-btn-sm whitespace-nowrap" disabled={testingTeams} onclick={runVKTeamsTest}>
									{testingTeams ? '…' : 'Тест'}
								</button>
							{/if}
						</div>
					</div>
				</div>

				{#if editAuthMode === 'vk_teams' && teamsTestMsg}
					<span class="kl-hint" style="color: {teamsTestOk ? 'var(--ok)' : 'var(--err)'};">{teamsTestMsg}</span>
				{/if}

				{#if editAuthMode === 'local_account' && accounts.length > 0}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliAcc" class="kl-label">Мой аккаунт VK / MAX</label>
						</div>
						<select id="editCliAcc" name="editCliAcc" class="kl-select" bind:value={editAccId}>
							{#each accounts as a}
								<option value={a.id}>{a.label} ({a.provider.toUpperCase()})</option>
							{/each}
						</select>
					</div>
				{/if}
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Для устройств (Keenetic)</span>
					<input type="checkbox" switch bind:checked={editExposeInNdms} aria-label="Показывать в Keenetic" />
				</div>
				{#if editExposeInNdms && policies.length > 0}
					<div class="flex flex-wrap gap-2">
						{#each policies as p}
							<label title={p.id} class="text-[13px] flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border cursor-pointer" style="border-color: var(--border-strong); background: var(--bg-input);">
								<input type="checkbox" checked={editPolicies.includes(p.id)} onchange={() => toggleEditPolicy(p.id)} />
								{p.description || p.id}
							</label>
						{/each}
					</div>
				{:else if !editExposeInNdms}
					<span class="kl-hint">Туннель скрыт из меню Keenetic и используется только для внутренней маршрутизации.</span>
				{/if}
			</div>
		{:else if editTab === 'server'}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Подключение</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliHost" class="kl-label">Адрес сервера</label>
						</div>
						<input id="editCliHost" class="kl-input mono" type="text" bind:value={editHost} required />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliPass" class="kl-label">Пароль профиля</label>
						</div>
						<div class="flex gap-1.5">
							<input id="editCliPass" class="kl-input mono flex-1 min-w-0" type={editShowPass ? 'text' : 'password'} bind:value={editPass} required />
							<button type="button" class="kl-btn kl-btn-sm kl-btn-icon-only shrink-0" onclick={() => (editShowPass = !editShowPass)} title={editShowPass ? 'Скрыть пароль' : 'Показать пароль'} aria-label={editShowPass ? 'Скрыть пароль' : 'Показать пароль'}>
								{#if editShowPass}
									<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"/><path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.526 13.526 0 0 0 2 12s3 7 10 7a9.74 9.74 0 0 0 5.39-1.61"/><line x1="2" x2="22" y1="2" y2="22"/></svg>
								{:else}
									<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
								{/if}
							</button>
						</div>
					</div>
				</div>

				{#if editEngine === 'qwdtt'}
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="editQwdttMode" class="kl-label">Режим работы</label>
								<InfoTip text="RAW быстрее и не запускает WireGuard. WireGuard нужен для серверов без RAW или как резерв." />
							</div>
							<select id="editQwdttMode" class="kl-select" bind:value={editQwdttMode}>
								<option value="raw">RAW (встроенный TUN)</option>
								<option value="wg">WireGuard (встроенный WG)</option>
							</select>
						</div>
						{#if editQwdttMode === 'wg'}
							<div class="flex flex-col gap-1.5">
								<div class="kl-label-row">
									<label for="editWgProto" class="kl-label">Транспорт WG</label>
									<InfoTip text="Direct (-notls) убирает двойное шифрование DTLS и экономит CPU; DTLS нужен для серверов без Direct-порта." />
								</div>
								<select
									id="editWgProto"
									class="kl-select"
									value={editNoTls ? 'direct' : 'dtls'}
									onchange={(e) => (editNoTls = (e.currentTarget as HTMLSelectElement).value === 'direct')}
								>
									<option value="direct">Direct (без DTLS, быстрее)</option>
									<option value="dtls">DTLS (совместимость)</option>
								</select>
							</div>
						{/if}
					</div>
				{/if}
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Порты ({editEngine === 'mrtt' ? 'UDP / TCP' : 'UDP'})</span>
					<span class="kl-mini-pill kl-mini-pill-ok">
						{editEngine === 'mrtt'
							? 'UDP активен'
							: editQwdttMode === 'wg'
								? editNoTls
									? 'WG · Direct активен'
									: 'WG · DTLS активен'
								: 'RAW активен'}
					</span>
				</div>

				{#if editEngine === 'qwdtt'}
					<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editQwdttMode !== 'wg' || editNoTls}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editQwdttMode === 'wg' && !editNoTls}<span class="kl-active-dot"></span>{/if}
								<label for="editCliDtls" class="kl-label">DTLS</label>
								<InfoTip text="Основной UDP-порт сервера для WG-over-DTLS." />
							</div>
							<input
								id="editCliDtls"
								class="kl-input mono mt-auto"
								class:kl-port-active={editQwdttMode === 'wg' && !editNoTls}
								type="number"
								min="0"
								max="65535"
								bind:value={editDtlsPort}
								required={editQwdttMode === 'wg' && !editNoTls}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editQwdttMode !== 'wg' || !editNoTls}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editQwdttMode === 'wg' && editNoTls}<span class="kl-active-dot"></span>{/if}
								<label for="editCliDirect" class="kl-label">Direct</label>
								<InfoTip text="Прямой UDP-порт WireGuard без DTLS (-notls; обычно DTLS + 2)." />
							</div>
							<input
								id="editCliDirect"
								class="kl-input mono mt-auto"
								class:kl-port-active={editQwdttMode === 'wg' && editNoTls}
								type="number"
								min="0"
								max="65535"
								bind:value={editDirectPort}
								required={editQwdttMode === 'wg' && editNoTls}
							/>
						</div>
						<div class="flex flex-col gap-1.5" class:kl-field-dim={editQwdttMode !== 'raw'}>
							<div class="kl-label-row whitespace-nowrap">
								{#if editQwdttMode === 'raw'}<span class="kl-active-dot"></span>{/if}
								<label for="editCliPort" class="kl-label">RAW</label>
								<InfoTip text="Рабочий UDP-порт RAW-туннеля (обычно DTLS + 3)." />
							</div>
							<input
								id="editCliPort"
								class="kl-input mono mt-auto"
								class:kl-port-active={editQwdttMode === 'raw'}
								type="number"
								min="1"
								max="65535"
								bind:value={editPort}
								oninput={() => (editRawPortExplicit = true)}
								required={editQwdttMode === 'raw'}
							/>
						</div>
					</div>
					{#if editQwdttMode === 'raw' && !editRawPortExplicit}
						<div class="text-[12px] px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
							В ссылке не был указан отдельный <span class="mono">&amp;raw=</span> порт — укажите RAW-порт вручную или переключите режим на <strong>WireGuard</strong>.
						</div>
					{/if}
				{:else}
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<span class="kl-active-dot"></span>
								<label for="editCliPort" class="kl-label">Порт сервера (UDP)</label>
								<InfoTip text="Основной UDP-порт сервера MRTT для туннельного трафика." />
							</div>
							<input id="editCliPort" class="kl-input mono kl-port-active" type="number" min="1" max="65535" bind:value={editPort} required />
						</div>
						{#if editHasSA}
							<div class="flex flex-col gap-1.5">
								<div class="kl-label-row">
									<label for="editCliBindPort" class="kl-label">Порт привязки (TCP)</label>
									<InfoTip text="TCP-порт для выдачи ключей клиентам. Может совпадать с UDP-портом." />
								</div>
								<input id="editCliBindPort" class="kl-input mono" type="number" min="1" max="65535" bind:value={editBindPort} />
							</div>
						{/if}
					</div>
				{/if}
			</div>

			<details class="kl-compact-import">
				<summary>
					<span>↻ Заменить параметры из новой ссылки</span>
					<InfoTip text="Перезапишет адрес, порты, пароль и привязку, сохранив имя, OpkgTun и политики Keenetic." />
				</summary>
				<div class="kl-compact-import-body">
					<input
						id="editNewLink"
						class="kl-input mono flex-1 min-w-0"
						type="text"
						placeholder={editEngine === 'qwdtt' ? 'qwdtt://... или wdtt://...' : 'mrtt://...'}
						bind:value={editNewLink}
					/>
					<button type="button" class="kl-btn kl-btn-sm whitespace-nowrap" disabled={editDecodingLink} onclick={applyNewLinkInEdit}>
						{editDecodingLink ? '…' : 'Подставить'}
					</button>
				</div>
			</details>
		{:else}
			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Транспорт и маскировка</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliWorkers" class="kl-label">Потоки (-n)</label>
							<InfoTip text="Количество параллельных TURN-потоков (кратно 9). Больше — выше скорость и нагрузка на CPU." />
						</div>
						<input id="editCliWorkers" class="kl-input mono" type="number" min="9" max="72" step="9" bind:value={editWorkers} />
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliTransport" class="kl-label">Транспорт</label>
							<InfoTip text="UDP быстрее; выберите TCP, если провайдер блокирует UDP-трафик." />
						</div>
						<select id="editCliTransport" class="kl-select" bind:value={editTransport}>
							<option value="udp">UDP</option>
							<option value="tcp">TCP</option>
						</select>
					</div>
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliObfs" class="kl-label">Маскировка</label>
							<InfoTip text={editEngine === 'qwdtt' ? 'Имитация медиа-трафика звонка: микс (аудио + видео, рекомендуется), аудио или видео.' : 'Имитация медиа-трафика звонка: аудио (audio) или видео (video).'} />
						</div>
						<select id="editCliObfs" class="kl-select" bind:value={editObfs}>
							{#if editEngine === 'qwdtt'}
								<option value="unified">Микс (аудио + видео)</option>
							{/if}
							<option value="audio">Аудио</option>
							<option value="video">Видео</option>
						</select>
					</div>
				</div>
				<div class="flex gap-1.5 items-center flex-wrap">
					{#each WORKER_PRESETS as n}
						<button
							type="button"
							class="kl-btn kl-btn-sm mono"
							style={editWorkers === n ? 'background: var(--accent-soft); color: var(--accent); border-color: var(--accent);' : ''}
							onclick={() => (editWorkers = n)}
						>{n} пот.</button>
					{/each}
				</div>
			</div>

			<div class="kl-section">
				<div class="kl-section-head">
					<span class="kl-section-title">Дополнительно</span>
				</div>
				<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
					{#if editEngine === 'mrtt'}
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="editNativeSrtp" class="kl-label">Режим SRTP</label>
								<InfoTip text="Маскировка под WebRTC-звонок. «Авто» попробует DTLS-SRTP и при ошибке переключится на обычный режим." />
							</div>
							<select id="editNativeSrtp" class="kl-select" bind:value={editNativeSrtp}>
								<option value="">По умолчанию (WRAP)</option>
								<option value="auto">Авто (DTLS → WRAP)</option>
								<option value="dtls">DTLS-SRTP (WebRTC)</option>
								<option value="wrap">WRAP-SRTP</option>
							</select>
						</div>
					{:else}
						<div class="flex flex-col gap-1.5">
							<div class="kl-label-row">
								<label for="editCliGoDns" class="kl-label">DNS для VK</label>
								<InfoTip text="DNS-сервер для поиска адресов VK." />
							</div>
							<select id="editCliGoDns" class="kl-select mono" bind:value={editGoDns}>
								<option value="yandex">yandex</option>
								<option value="cloudflare">cloudflare</option>
								<option value="google">google</option>
								<option value="doh-yandex">doh-yandex (DoH)</option>
								<option value="operator">operator (роутер)</option>
							</select>
						</div>
					{/if}
					<div class="flex flex-col gap-1.5">
						<div class="kl-label-row">
							<label for="editCliDevId" class="kl-label">Device ID</label>
							<InfoTip text="Уникальный идентификатор устройства для привязки на сервере." />
						</div>
						<input id="editCliDevId" class="kl-input mono" type="text" bind:value={editDeviceId} placeholder="Авто" />
					</div>
				</div>
			</div>
		{/if}

		</div>

		<div class="kl-dialog-footer">
			<button type="button" class="kl-btn" onclick={() => editDlg?.close()}>Отмена</button>
			<button type="submit" class="kl-btn kl-btn-primary" disabled={savingEdit}>
				{savingEdit ? 'Сохранение…' : 'Сохранить'}
			</button>
		</div>
	</form>
</dialog>

<!-- Unified Live Log Modal (PID displayed here!) -->
<dialog
	bind:this={logDlg}
	closedby="any"
	onclose={() => (logInstId = '')}
	aria-labelledby="logDlgTitle"
	class="kl-dialog"
	style="width: min(680px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === logDlg) logDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2.5 min-w-0">
			<span class="kl-status-dot" class:up={logState === 'up'} class:err={logState === 'error'}></span>
			<h2 id="logDlgTitle" class="text-[16px] font-bold m-0 truncate">Живой лог: {logTitle}</h2>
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
		>{logLines.length ? logLines.join('\n') : 'Лог пока пуст'}</pre>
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
