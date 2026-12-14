<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import { page } from '$app/state';
	import { api, APIError, type BranchInfo, type ComponentInfo, type SystemResources, type UpdateInfo } from '$lib/api';
	import { app } from '$lib/app.svelte';
	import { copyText } from '$lib/clipboard';
	import { theme, type ThemeMode } from '$lib/theme.svelte';
	import { ui } from '$lib/ui.svelte';

	type SettingsTab = 'general' | 'components' | 'updates' | 'access' | 'system';

	const tabs: { id: SettingsTab; label: string }[] = [
		{ id: 'general', label: 'Общие' },
		{ id: 'components', label: 'Компоненты' },
		{ id: 'updates', label: 'Обновления' },
		{ id: 'access', label: 'Доступ' },
		{ id: 'system', label: 'Система' }
	];

	let activeTab = $state<SettingsTab>('general');
	let tabButtons = $state<(HTMLButtonElement | null)[]>([]);

	let busyCompId = $state<string | null>(null);
	let busyArtifactKey = $state<string | null>(null);
	let restartHintByComp = $state<Record<string, string[]>>({});
	let refreshingComps = $state(false);
	let autoRefreshedManifest = $state(false);
	let installWizardId = $state<string | null>(null);
	let selectedArtifacts = $state<Record<string, boolean>>({});
	let confirmUninstallId = $state<string | null>(null);
	let uninstallPurgeData = $state(false);
	let coresDlg: HTMLDialogElement | undefined;
	let coresDlgCompId = $state<string | null>(null);
	const coresDlgComp = $derived(app.components.find((c) => c.id === coresDlgCompId) ?? null);

	let listenPort = $state(app.settings?.listenPort ?? 7780);
	let selectedBranch = $state(app.settings?.updateBranch || 'main');

	let saving = $state(false);
	let errorMsg = $state('');
	let restartNote = $state(false);
	let restartingSvc = $state(false);

	let branches = $state<BranchInfo[]>([]);
	let loadingBranches = $state(false);
	let branchesErr = $state('');

	let changelogDlg: HTMLDialogElement | undefined;
	let changelogLoading = $state(false);
	let changelogErr = $state('');
	let changelogBranch = $state('');
	let changelogMd = $state('');

	type ChangelogGroup = {
		title: string;
		paragraphs: string[];
		items: string[];
	};

	type ChangelogSection = {
		heading: string;
		paragraphs: string[];
		groups: ChangelogGroup[];
		items: string[];
	};

	const parsedChangelog = $derived.by<ChangelogSection[]>(() => {
		if (!changelogMd) return [];
		const sections: ChangelogSection[] = [];
		let curSec: ChangelogSection | null = null;
		let curGroup: ChangelogGroup | null = null;

		for (const rawLine of changelogMd.split(/\r?\n/)) {
			const line = rawLine.trim();
			if (!line) continue;
			if (line.startsWith('## ')) {
				curSec = { heading: line.slice(3).trim(), paragraphs: [], groups: [], items: [] };
				curGroup = null;
				sections.push(curSec);
			} else if (line.startsWith('### ') && curSec) {
				curGroup = { title: line.slice(4).trim(), paragraphs: [], items: [] };
				curSec.groups.push(curGroup);
			} else if (line.startsWith('- ') && curSec) {
				const text = line.slice(2).trim();
				if (curGroup) curGroup.items.push(text);
				else curSec.items.push(text);
			} else if (curSec && !line.startsWith('#')) {
				if (curGroup) curGroup.paragraphs.push(line);
				else curSec.paragraphs.push(line);
			}
		}

		// Убираем пустые секции (например, пустой [Unreleased] на стабильной ветке main)
		return sections
			.map((s) => ({
				...s,
				groups: s.groups.filter((g) => g.items.length > 0 || g.paragraphs.length > 0)
			}))
			.filter((s) => s.items.length > 0 || s.paragraphs.length > 0 || s.groups.length > 0);
	});

	type MdToken = { kind: 'text' | 'bold' | 'code' | 'link'; text: string; href?: string };

	function tokenizeMdInline(input: string): MdToken[] {
		const out: MdToken[] = [];
		const re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\(https?:\/\/[^)\s]+\))/g;
		let last = 0;
		let m: RegExpExecArray | null;
		while ((m = re.exec(input)) !== null) {
			if (m.index > last) {
				out.push({ kind: 'text', text: input.slice(last, m.index) });
			}
			const tok = m[0];
			if (tok.startsWith('**') && tok.endsWith('**')) {
				out.push({ kind: 'bold', text: tok.slice(2, -2) });
			} else if (tok.startsWith('`') && tok.endsWith('`')) {
				out.push({ kind: 'code', text: tok.slice(1, -1) });
			} else if (tok.startsWith('[')) {
				const sep = tok.indexOf('](');
				if (sep > 1) {
					out.push({ kind: 'link', text: tok.slice(1, sep), href: tok.slice(sep + 2, -1) });
				} else {
					out.push({ kind: 'text', text: tok });
				}
			}
			last = re.lastIndex;
		}
		if (last < input.length) {
			out.push({ kind: 'text', text: input.slice(last) });
		}
		return out;
	}

	async function openChangelog() {
		const br = effectiveBranch;
		changelogBranch = br;
		changelogErr = '';
		changelogDlg?.showModal();
		changelogLoading = true;
		try {
			const res = await api.updateChangelog(br);
			changelogBranch = res.branch || br;
			changelogMd = res.markdown ?? '';
		} catch (e) {
			changelogErr = e instanceof APIError ? e.message : 'Не удалось загрузить список изменений';
		} finally {
			changelogLoading = false;
		}
	}

	let svcLogDlg: HTMLDialogElement | undefined;
	let svcLogLines = $state<string[]>([]);
	let svcLogLoading = $state(false);
	let svcLogPreEl: HTMLPreElement | undefined;

	let resources = $state<SystemResources | null>(null);
	let resourcesLoading = $state(false);
	let resourcesAuto = $state(false);
	let resourcesTimer: ReturnType<typeof setInterval> | null = null;
	let resourcesInFlight = false;

	async function loadResources(silent = false) {
		if (resourcesInFlight) return;
		resourcesInFlight = true;
		if (!silent) resourcesLoading = true;
		try {
			resources = await api.systemResources();
		} catch {
			// keep previous snapshot on transient failure
		} finally {
			resourcesInFlight = false;
			resourcesLoading = false;
		}
	}

	function stopResourcesPolling() {
		if (resourcesTimer) {
			clearInterval(resourcesTimer);
			resourcesTimer = null;
		}
	}

	function syncResourcesPolling() {
		stopResourcesPolling();
		if (activeTab !== 'system') return;
		void loadResources(resources !== null);
		if (!resourcesAuto) return;
		resourcesTimer = setInterval(() => {
			if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;
			void loadResources(true);
		}, 3000);
	}

	function pctWidth(v: number): string {
		const clamped = Math.max(0, Math.min(100, Number.isFinite(v) ? v : 0));
		return `${clamped.toFixed(1)}%`;
	}

	function routerMemPct(res: SystemResources | null): number {
		if (!res || res.memTotalMb <= 0) return 0;
		return Math.min(100, (res.memUsedMb / res.memTotalMb) * 100);
	}

	function roleBadge(role: string): string {
		switch (role) {
			case 'daemon':
				return 'ядро';
			case 'server':
				return 'сервер';
			case 'client':
				return 'клиент';
			default:
				return 'процесс';
		}
	}

	function componentsSummary(): string {
		const installed = app.components.filter((c) => c.installed);
		if (installed.length === 0) return 'нет установленных';
		return installed
			.map((c) => {
				const cores = (c.cores ?? [])
					.filter((cr) => cr.installed)
					.map((cr) => `${cr.engine.toUpperCase()} ${cr.version || 'local'}`)
					.join(', ');
				return cores ? `${c.name} (${cores})` : c.name;
			})
			.join('; ');
	}

	async function copySystemInfoForIssue() {
		const si = app.systemInfo;
		const res = resources;
		const ramLine = res
			? `- **Память (RAM):** свободно ${Math.round(res.memFreeMb)} / ${Math.round(res.memTotalMb)} МБ (весь keenloom: ${res.keenloomRssMb.toFixed(1)} МБ / ${res.keenloomRssPct.toFixed(1)}%, процессов: ${res.processes.length})`
			: `- **Память (RAM):** свободно ${si?.memFreeMB ?? 0} / ${si?.memTotalMB ?? 0} МБ (keenloom: ${si?.appAllocMB ?? 0} МБ)`;
		const lines = [
			`- **Модель роутера:** ${si?.router?.model || si?.hostname || '—'}`,
			`- **KeeneticOS:** ${si?.router?.release || '—'}`,
			`- **Ядро Linux:** ${si?.kernelRelease || '—'}`,
			`- **Архитектура:** ${si?.entwareArch || si?.router?.arch || si?.goArch || '—'} (${si?.goOS ?? '—'}/${si?.goArch ?? '—'})`,
			`- **keenloom:** ${si?.version ?? '—'} · \`${si?.commit ?? '—'}\` (ветка: \`${si?.updateBranch || 'main'}\`)`,
			...(res
				? [
						`- **CPU:** роутер ${res.routerCpuPct.toFixed(1)}% · весь keenloom ${res.keenloomCpuPct.toFixed(1)}% (${res.cpuCores} ядер${res.loadAvg?.length ? `, LA ${res.loadAvg.map((x) => x.toFixed(2)).join(' / ')}` : ''})`
					]
				: []),
			ramLine,
			`- **Компоненты и ядра:** ${componentsSummary()}`,
			`- **NDMS / Хуки:** ${si?.ndmsReady ? `${si.router.transportMode.toUpperCase()} OK` : 'Офлайн'} · хуки ${si?.hooksInstalled ? 'установлены' : 'не установлены'}`
		];
		const ok = await copyText(lines.join('\n'));
		app.notify(ok ? 'Диагностика скопирована — вставьте в GitHub Issue' : 'Не удалось скопировать');
	}

	async function refreshServiceLogs() {
		svcLogLoading = true;
		try {
			const res = await api.systemLogs(300);
			svcLogLines = res.lines ?? [];
			await tick();
			if (svcLogPreEl) svcLogPreEl.scrollTop = svcLogPreEl.scrollHeight;
		} catch (e) {
			app.notifyError(e instanceof APIError ? e.message : 'Ошибка загрузки лога службы');
		} finally {
			svcLogLoading = false;
		}
	}

	async function openServiceLogs() {
		svcLogDlg?.showModal();
		await refreshServiceLogs();
	}

	async function copyServiceLogs() {
		const ok = await copyText(svcLogLines.join('\n'), svcLogDlg);
		app.notify(ok ? 'Лог службы скопирован' : 'Не удалось скопировать лог');
	}

	let checkingUpd = $state(false);
	let applyingUpd = $state(false);
	let updProgress = $state(0);
	let updStage = $state('');
	let updInfo = $state<UpdateInfo | null>(null);
	let updErr = $state('');

	$effect(() => {
		if (app.settings) {
			listenPort = app.settings.listenPort;
			if (!selectedBranch) {
				selectedBranch = app.settings.updateBranch || 'main';
			}
		}
	});

	$effect(() => {
		if (!updInfo && app.updateInfo && app.updateInfo.branch === effectiveBranch) {
			updInfo = app.updateInfo;
		}
	});

	const effectiveBranch = $derived(selectedBranch || 'main');
	const selectedBranchMeta = $derived(branches.find((b) => b.name === effectiveBranch) ?? null);
	const savedBranch = $derived(app.settings?.updateBranch || 'main');

	const hasNativeFocusgroup = $derived(
		typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'focusGroup')
	);

	function selectTab(id: SettingsTab, shouldFocus = false) {
		activeTab = id;
		const idx = tabs.findIndex((t) => t.id === id);
		const btn = tabButtons[idx];
		if (btn) {
			if (shouldFocus) btn.focus();
			try {
				(btn as HTMLElement).scrollIntoView({ block: 'nearest', inline: 'nearest' });
			} catch {
				// ignore
			}
		}
		if (id === 'updates' && branches.length === 0 && !loadingBranches) {
			void loadBranches();
		}
		if (id === 'components') {
			void ensureComponentsManifest();
		}
		syncResourcesPolling();
	}

	function onTabKeydown(e: KeyboardEvent, idx: number) {
		if (hasNativeFocusgroup) return;
		let next: number | null = null;
		if (e.key === 'ArrowRight') next = (idx + 1) % tabs.length;
		else if (e.key === 'ArrowLeft') next = (idx - 1 + tabs.length) % tabs.length;
		else if (e.key === 'Home') next = 0;
		else if (e.key === 'End') next = tabs.length - 1;
		if (next !== null) {
			e.preventDefault();
			selectTab(tabs[next].id, true);
		}
	}

	function syncBeforeMatch(node: HTMLElement, tabId: SettingsTab) {
		const onBeforeMatch = () => {
			activeTab = tabId;
		};
		node.addEventListener('beforematch', onBeforeMatch);
		return {
			destroy() {
				node.removeEventListener('beforematch', onBeforeMatch);
			}
		};
	}

	async function loadBranches() {
		loadingBranches = true;
		branchesErr = '';
		try {
			const res = await api.listUpdateBranches();
			branches = res.branches ?? [];
			if (!selectedBranch) {
				selectedBranch = res.activeBranch || 'main';
			}
		} catch (err) {
			branchesErr = err instanceof APIError ? err.message : 'Не удалось получить список веток с GitHub';
		} finally {
			loadingBranches = false;
		}
	}

	onMount(() => {
		const urlTab = page.url.searchParams.get('tab') as SettingsTab | null;
		if (urlTab && tabs.some((t) => t.id === urlTab)) {
			activeTab = urlTab;
		}
		selectedBranch = app.settings?.updateBranch || 'main';
		void loadBranches();
		void app.refreshComponents().then(() => {
			if (activeTab === 'components') {
				void ensureComponentsManifest();
			}
		});
		syncResourcesPolling();
	});

	onDestroy(() => {
		stopResourcesPolling();
	});

	async function ensureComponentsManifest() {
		if (autoRefreshedManifest || refreshingComps) return;
		const hasLatest = app.components.some((c) => c.cores?.some((k) => Boolean(k.latestVersion)));
		if (hasLatest) {
			autoRefreshedManifest = true;
			return;
		}
		autoRefreshedManifest = true;
		refreshingComps = true;
		try {
			app.components = await api.refreshComponents();
		} catch {
			// silent background check on first open
		} finally {
			refreshingComps = false;
		}
	}

	function categoryLabel(cat: string): string {
		switch (cat) {
			case 'tunnels':
				return 'Туннели';
			case 'routing':
				return 'Маршрутизация';
			default:
				return 'Инструменты';
		}
	}

	async function refreshComponentsCatalog() {
		refreshingComps = true;
		try {
			app.components = await api.refreshComponents();
			app.notifySuccess('Список версий ядер обновлён');
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Не удалось проверить обновления ядер');
		} finally {
			refreshingComps = false;
		}
	}

	function openCoresModal(compId: string) {
		coresDlgCompId = compId;
		void ensureComponentsManifest();
		coresDlg?.showModal();
	}

	function closeMoreMenu(e: Event) {
		(e.currentTarget as HTMLElement | null)?.closest('details')?.removeAttribute('open');
	}

	function handleWindowClick(e: MouseEvent) {
		const target = e.target as HTMLElement | null;
		document.querySelectorAll('details.kl-more-menu[open]').forEach((el) => {
			if (!target || !el.contains(target)) {
				el.removeAttribute('open');
			}
		});
	}

	function compCoreUpdatesCount(comp: ComponentInfo): number {
		if (!comp.installed || !comp.cores) return 0;
		return comp.cores.filter((c) => c.installed && c.updateAvailable).length;
	}

	function formatCoresSummary(comp: ComponentInfo): string {
		if (!comp.cores || comp.cores.length === 0) return '';
		const installed = comp.cores.filter((c) => c.installed);
		if (installed.length === 0) return 'Ядра не установлены';
		return installed.map((c) => `${c.engine.toUpperCase()} ${c.version || ''}`.trim()).join(' · ');
	}

	function openInstallWizard(comp: ComponentInfo) {
		if (!comp.cores || comp.cores.length === 0) {
			void installComp(comp, []);
			return;
		}
		const sel: Record<string, boolean> = {};
		for (const core of comp.cores) {
			sel[core.engine] = true;
		}
		selectedArtifacts = sel;
		installWizardId = comp.id;
		void ensureComponentsManifest();
	}

	async function installComp(comp: ComponentInfo, artifacts?: string[]) {
		busyCompId = comp.id;
		try {
			await api.installComponent(comp.id, artifacts);
			await app.refreshComponents();
			installWizardId = null;
			app.notifySuccess(`Компонент «${comp.name}» установлен`);
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка установки компонента');
		} finally {
			busyCompId = null;
		}
	}

	function markCoreRestartHint(compId: string, engine: string) {
		const cur = restartHintByComp[compId] ?? [];
		if (cur.includes(engine)) return;
		restartHintByComp = {
			...restartHintByComp,
			[compId]: [...cur, engine]
		};
	}

	function clearCoreRestartHint(compId: string, engine?: string) {
		const cur = restartHintByComp[compId];
		if (!cur || cur.length === 0) return;
		if (!engine) {
			const next = { ...restartHintByComp };
			delete next[compId];
			restartHintByComp = next;
			return;
		}
		const filtered = cur.filter((e) => e !== engine);
		if (filtered.length === 0) {
			const next = { ...restartHintByComp };
			delete next[compId];
			restartHintByComp = next;
		} else {
			restartHintByComp = { ...restartHintByComp, [compId]: filtered };
		}
	}

	async function installArtifact(comp: ComponentInfo, engine: string) {
		const key = `${comp.id}:${engine}`;
		const prevCore = comp.cores?.find((c) => c.engine === engine);
		const wasInstalled = Boolean(prevCore?.installed);
		const hadUpdate = Boolean(prevCore?.updateAvailable);
		const needsRestartHint = wasInstalled || (comp.summary?.activeCount ?? 0) > 0;
		busyArtifactKey = key;
		try {
			await api.installComponentArtifact(comp.id, engine);
			await app.refreshComponents();
			if (needsRestartHint) {
				markCoreRestartHint(comp.id, engine);
				app.notify(
					`Ядро ${engine.toUpperCase()} ${hadUpdate ? 'обновлено' : 'переустановлено'} — перезапустите запущенные туннели и серверы, чтобы применить новую версию`,
					'warn'
				);
			} else {
				app.notifySuccess(`Ядро ${engine.toUpperCase()} установлено`);
			}
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : `Ошибка установки ядра ${engine}`);
		} finally {
			busyArtifactKey = null;
		}
	}

	async function uploadArtifact(comp: ComponentInfo, engine: string, e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file) return;
		const key = `${comp.id}:${engine}`;
		const prevCore = comp.cores?.find((c) => c.engine === engine);
		const needsRestartHint = Boolean(prevCore?.installed) || (comp.summary?.activeCount ?? 0) > 0;
		busyArtifactKey = key;
		try {
			const fd = new FormData();
			fd.append('file', file);
			const res = await fetch(
				`/api/components/${encodeURIComponent(comp.id)}/artifacts/${encodeURIComponent(engine)}/upload`,
				{
					method: 'POST',
					credentials: 'same-origin',
					body: fd
				}
			);
			const data = await res.json().catch(() => ({}));
			if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
			await app.refreshComponents();
			if (needsRestartHint) {
				markCoreRestartHint(comp.id, engine);
				app.notify(
					`Архив ядра ${engine.toUpperCase()} загружен — перезапустите запущенные туннели и серверы, чтобы применить новую версию`,
					'warn'
				);
			} else {
				app.notifySuccess(`Архив ядра ${engine.toUpperCase()} загружен и распакован`);
			}
		} catch (err) {
			app.notifyError(err instanceof Error ? err.message : 'Ошибка загрузки архива ядра');
		} finally {
			busyArtifactKey = null;
			input.value = '';
		}
	}

	async function deleteArtifact(comp: ComponentInfo, engine: string) {
		const key = `${comp.id}:${engine}`;
		busyArtifactKey = key;
		try {
			await api.deleteComponentArtifact(comp.id, engine);
			clearCoreRestartHint(comp.id, engine);
			await app.refreshComponents();
			app.notify(`Ядро ${engine.toUpperCase()} удалено`);
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : `Ошибка удаления ядра ${engine}`);
		} finally {
			busyArtifactKey = null;
		}
	}

	async function toggleComp(comp: ComponentInfo) {
		busyCompId = comp.id;
		try {
			if (comp.enabled) {
				await api.disableComponent(comp.id);
				app.notify(`Компонент «${comp.name}» отключён`);
			} else {
				await api.enableComponent(comp.id);
				app.notifySuccess(`Компонент «${comp.name}» включён`);
			}
			await app.refreshComponents();
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка переключения компонента');
		} finally {
			busyCompId = null;
		}
	}

	async function confirmUninstall(comp: ComponentInfo) {
		busyCompId = comp.id;
		try {
			await api.uninstallComponent(comp.id, uninstallPurgeData);
			await app.refreshComponents();
			confirmUninstallId = null;
			uninstallPurgeData = false;
			app.notify(`Компонент «${comp.name}» удалён`);
		} catch (err) {
			app.notifyError(err instanceof APIError ? err.message : 'Ошибка удаления компонента');
		} finally {
			busyCompId = null;
		}
	}

	async function saveSettings(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		errorMsg = '';
		restartNote = false;
		try {
			const res = await api.patchSettings({
				listenPort: Number(listenPort)
			});
			app.settings = res.settings;
			restartNote = res.restartRequired;
			app.notify('Настройки сохранены в settings.json');
		} catch (err) {
			errorMsg = err instanceof APIError ? err.message : 'Ошибка сохранения';
		} finally {
			saving = false;
		}
	}

	async function checkUpdate() {
		checkingUpd = true;
		updErr = '';
		try {
			updInfo = await api.checkSelfUpdate(effectiveBranch, false);
			if (updInfo.branch === (app.settings?.updateBranch || 'main')) {
				app.updateInfo = updInfo;
			}
			if (updInfo.updateAvailable) {
				app.notify(`Ветка ${updInfo.branch}: доступна сборка ${updInfo.latestVersion}`);
			} else {
				app.notify(`Ветка ${updInfo.branch}: установлена актуальная сборка (${updInfo.latestVersion})`);
			}
		} catch (err) {
			updInfo = null;
			updErr = err instanceof APIError ? err.message : 'Ошибка проверки обновлений';
			app.notifyError(updErr);
		} finally {
			checkingUpd = false;
		}
	}

	async function applyUpdate(force = false) {
		const targetVer = updInfo?.latestVersion ?? '';
		const prevVer = updInfo?.currentVersion ?? app.systemInfo?.version ?? '';
		const branchToInstall = effectiveBranch;
		applyingUpd = true;
		updErr = '';
		updProgress = 15;
		updStage = `Скачивание .ipk из ветки ${branchToInstall} и проверка SHA-256…`;
		try {
			const res = await api.applySelfUpdate({
				branch: branchToInstall,
				force,
				saveBranch: true
			});
			if (!res.updated) {
				updProgress = 0;
				updStage = '';
				applyingUpd = false;
				app.notify(res.message);
				return;
			}
			updProgress = 45;
			updStage = 'Установка через opkg и перезапуск keenloom…';

			let sawOffline = false;
			for (let i = 0; i < 40; i++) {
				await new Promise((r) => setTimeout(r, 1500));
				updProgress = Math.min(92, 45 + Math.round((i / 40) * 45));
				try {
					const r = await fetch('/api/system/info', { credentials: 'same-origin', cache: 'no-store' });
					if (r.ok) {
						const info = (await r.json()) as { version?: string };
						const ver = info.version ?? '';
						if ((targetVer && ver === targetVer && sawOffline) || (targetVer && ver === targetVer && ver !== prevVer) || (sawOffline && i >= 3)) {
							updProgress = 100;
							updStage = `Установлено (${ver || targetVer})! Перезагрузка интерфейса…`;
							setTimeout(() => location.reload(), 600);
							return;
						}
					} else if (r.status === 401 && sawOffline) {
						updProgress = 100;
						updStage = 'Панель перезапустилась! Перезагрузка интерфейса…';
						setTimeout(() => location.reload(), 600);
						return;
					}
				} catch {
					sawOffline = true;
					updStage = 'Перезапуск сервиса keenloom на роутере…';
				}
			}
			updStage = 'Таймаут ожидания — обновите страницу вручную.';
			applyingUpd = false;
		} catch (err) {
			updProgress = 0;
			updStage = '';
			applyingUpd = false;
			updErr = err instanceof APIError ? err.message : 'Ошибка обновления';
			app.notifyError(updErr);
		}
	}

	async function restartKeenloom() {
		restartingSvc = true;
		try {
			const res = await api.restartService();
			app.notify(res.message);
			setTimeout(() => location.reload(), 3500);
		} catch (err) {
			restartingSvc = false;
			app.notifyError(err instanceof APIError ? err.message : 'Не удалось перезапустить службу');
		}
	}

	function formatSize(bytes?: number): string {
		if (!bytes) return '—';
		return `${(bytes / (1024 * 1024)).toFixed(2)} МБ`;
	}

	function formatUptime(sec: number): string {
		if (sec < 60) return `${sec}с`;
		const m = Math.floor(sec / 60);
		if (m < 60) return `${m}м`;
		const h = Math.floor(m / 60);
		return `${h}ч ${m % 60}м`;
	}
</script>

<svelte:window onclick={handleWindowClick} />

<div>
	<!-- Accessible Horizontal Underline Tabs -->
	<div
		class="kl-tablist kl-tablist-settings"
		role="tablist"
		focusgroup="tablist nomemory"
		aria-label="Разделы настроек"
	>
		{#each tabs as t, i (t.id)}
			{@const selected = activeTab === t.id}
			<button
				bind:this={tabButtons[i]}
				type="button"
				role="tab"
				id="set-tab-{t.id}"
				class="kl-tab"
				aria-selected={selected}
				focusgroupstart={selected ? '' : undefined}
				tabindex={hasNativeFocusgroup ? undefined : selected ? 0 : -1}
				onclick={() => selectTab(t.id)}
				onfocus={() => {
					if (activeTab !== t.id) selectTab(t.id);
				}}
				onkeydown={(e) => onTabKeydown(e, i)}
			>
				<span>{t.label}</span>
				{#if t.id === 'components' && app.activeComponents.length > 0}
					<span class="kl-tab-count tabular">{app.activeComponents.length}</span>
				{/if}
				{#if t.id === 'components' && app.coreUpdatesCount > 0}
					<span
						class="inline-block w-2 h-2 rounded-full"
						style="background: var(--warn);"
						title="Доступны обновления ядер ({app.coreUpdatesCount})"
					></span>
				{/if}
				{#if t.id === 'updates' && (updInfo?.updateAvailable || app.updateInfo?.updateAvailable)}
					<span class="kl-tab-count">1</span>
				{/if}
			</button>
		{/each}
	</div>

	<div class="kl-tabpanels">
		<!-- TAB 1: ОБЩИЕ -->
		<div
			role="tabpanel"
			id="set-panel-general"
			aria-labelledby="set-tab-general"
			hidden={activeTab === 'general' ? undefined : ('until-found' as unknown as boolean)}
			use:syncBeforeMatch={'general'}
		>
			<div class="kl-tabpanel-body">
				<div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
					<!-- Left column -->
					<div class="flex flex-col gap-4">
						<section class="kl-card p-5 flex flex-col gap-3.5">
							<div class="flex items-start gap-3">
								<span class="kl-card-icon err">
									<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
										<path d="M18.36 6.64a9 9 0 1 1-12.73 0" />
										<line x1="12" y1="2" x2="12" y2="12" />
									</svg>
								</span>
								<div class="min-w-0">
									<h2 class="text-[16px] font-semibold m-0">Действия</h2>
									<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">Управление фоновой службой keenloom на роутере.</p>
								</div>
							</div>

							<div class="flex items-center justify-between gap-4 pt-3.5 border-t" style="border-color: var(--border);">
								<div class="min-w-0">
									<div class="text-[14px] font-medium">Перезапуск keenloom</div>
									<div class="text-[13px]" style="color: var(--text-muted);">Без перезагрузки роутера</div>
								</div>
								<button type="button" class="kl-btn kl-btn-sm flex-none" disabled={restartingSvc} onclick={restartKeenloom}>
									{restartingSvc ? 'Перезапуск…' : 'Перезапустить'}
								</button>
							</div>
						</section>

						<section class="kl-card p-5 flex flex-col gap-3.5">
							<div class="flex items-start gap-3">
								<span class="kl-card-icon teal">
									<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
										<circle cx="12" cy="12" r="10" />
										<path d="M12 6v6l4 2" />
									</svg>
								</span>
								<div class="min-w-0">
									<h2 class="text-[16px] font-semibold m-0">Текущая сборка</h2>
									<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">
										Активная версия и ветка обновлений на этом роутере.
									</p>
								</div>
							</div>

							<div class="flex items-center justify-between gap-4 flex-wrap pt-3.5 border-t" style="border-color: var(--border);">
								<div class="flex items-center gap-6 text-[14px]">
									<div>
										<div class="text-[12px]" style="color: var(--text-faint);">Версия</div>
										<div class="mono font-semibold mt-0.5">{app.systemInfo?.version ?? '—'}</div>
									</div>
									<div>
										<div class="text-[12px]" style="color: var(--text-faint);">Ветка обновлений</div>
										<div class="mono font-semibold mt-0.5">{savedBranch}</div>
									</div>
								</div>
								<button type="button" class="kl-btn kl-btn-sm flex-none" onclick={() => selectTab('updates')}>
									Обновления →
								</button>
							</div>
						</section>
					</div>

					<!-- Right column -->
					<section class="kl-card p-5 flex flex-col gap-3.5">
						<div class="flex items-start gap-3">
							<span class="kl-card-icon indigo">
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
									<circle cx="13.5" cy="6.5" r=".5" fill="currentColor" />
									<circle cx="17.5" cy="10.5" r=".5" fill="currentColor" />
									<circle cx="8.5" cy="7.5" r=".5" fill="currentColor" />
									<circle cx="6.5" cy="12.5" r=".5" fill="currentColor" />
									<path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.926 0 1.648-.746 1.648-1.688 0-.437-.18-.835-.437-1.125-.29-.289-.438-.652-.438-1.125a1.64 1.64 0 0 1 1.668-1.668h1.996c3.051 0 5.555-2.503 5.555-5.554C21.965 6.012 17.461 2 12 2z" />
								</svg>
							</span>
							<div class="min-w-0">
								<h2 class="text-[16px] font-semibold m-0">Внешний вид</h2>
								<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">Применяется сразу и сохраняется локально в этом браузере.</p>
							</div>
						</div>

						<div class="flex items-center justify-between gap-4 pt-3.5 border-t" style="border-color: var(--border);">
							<label for="selTheme" class="min-w-0 flex-1">
								<div class="text-[14px] font-medium">Цветовая схема</div>
								<div class="text-[13px]" style="color: var(--text-muted);">
									Сейчас: {theme.mode === 'system' ? (theme.systemDark ? 'тёмная' : 'светлая') : theme.mode === 'dark' ? 'тёмная' : 'светлая'}
								</div>
							</label>
							<select
								id="selTheme"
								name="theme"
								class="kl-select flex-none"
								style="width: auto; min-width: 150px;"
								value={theme.mode}
								onchange={(e) => theme.set((e.currentTarget as HTMLSelectElement).value as ThemeMode)}
							>
								<option value="dark">Тёмная</option>
								<option value="light">Светлая</option>
								<option value="system">Системная</option>
							</select>
						</div>

						<div class="flex items-center justify-between gap-4 pt-3.5 border-t" style="border-color: var(--border);">
							<div class="min-w-0">
								<div class="text-[14px] font-medium">Показывать сводку</div>
								<div class="text-[13px]" style="color: var(--text-muted);">Краткая статистика вверху вкладок «Клиенты» и «Серверы»</div>
							</div>
							<input
								type="checkbox"
								switch
								checked={ui.showSummary}
								onchange={(e) => ui.setShowSummary((e.currentTarget as HTMLInputElement).checked)}
								aria-label="Показывать сводку"
							/>
						</div>
					</section>
				</div>
			</div>
		</div>

		<!-- TAB 2: КОМПОНЕНТЫ -->
		<div
			role="tabpanel"
			id="set-panel-components"
			aria-labelledby="set-tab-components"
			hidden={activeTab === 'components' ? undefined : ('until-found' as unknown as boolean)}
			use:syncBeforeMatch={'components'}
		>
			<div class="kl-tabpanel-body">
				<div class="flex flex-col gap-4">
					<div class="kl-card p-4 flex items-center justify-between flex-wrap gap-3">
<div>
							<div class="flex items-center gap-2 flex-wrap">
								<div class="font-semibold text-[16px]">Компоненты keenloom</div>
								{#if app.systemInfo?.coresManifestBranchTag}
									<span
										class="kl-badge kl-badge-blue mono"
										title="Для текущей веточной сборки автоматически используются тестовые ядра из {app.systemInfo.coresManifestBranchTag} (при отсутствии — откат на cores-latest)"
									>
										ядра: {app.systemInfo.coresManifestBranchTag}
									</span>
								{/if}
							</div>
							<div class="text-[13px] mt-0.5" style="color: var(--text-muted);">
								Устанавливайте только нужные инструменты и их ядра. Неустановленные компоненты скрыты из меню и не расходуют ресурсы роутера.
							</div>
						</div>
						<button
							type="button"
							class="kl-btn kl-btn-sm"
							title="Загружает актуальные версии ядер с GitHub"
							disabled={refreshingComps}
							onclick={refreshComponentsCatalog}
						>
							{refreshingComps ? 'Проверка…' : 'Проверить обновления'}
						</button>
					</div>

					<div class="grid grid-cols-1 md:grid-cols-2 gap-3">
						{#each app.components as comp (comp.id)}
							{@const busy = busyCompId === comp.id}
							{@const coreUpdates = compCoreUpdatesCount(comp)}
							{@const metaParts = [categoryLabel(comp.category), comp.badge, comp.requiresOsMajor ? `KeeneticOS ${comp.requiresOsMajor}.x+` : ''].filter(Boolean)}
							<article class="kl-card p-4 flex flex-col justify-between gap-3.5">
								<div class="flex flex-col gap-2.5">
									<div class="flex items-start justify-between gap-2.5">
										<div class="min-w-0">
											<div class="flex items-center gap-2.5 min-w-0">
												<span
													class="kl-status-dot"
													class:up={comp.state === 'active'}
													class:warn={comp.state === 'disabled'}
													class:err={comp.state === 'error'}
													title={comp.state === 'active' ? 'Активен' : comp.state === 'disabled' ? 'Отключён' : comp.state === 'error' ? 'Ошибка' : 'Не установлен'}
												></span>
												<h3 class="text-[15px] font-semibold m-0 truncate">{comp.name}</h3>
											</div>
											{#if metaParts.length > 0}
												<div class="text-[12px] mt-0.5 truncate" style="color: var(--text-faint);">
													{metaParts.join(' · ')}
												</div>
											{/if}
										</div>

										{#if comp.installed}
											<div class="flex items-center gap-2 flex-none">
												<details class="kl-more-menu">
													<summary aria-label="Действия с компонентом {comp.name}" title="Действия">
														<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
															<circle cx="5" cy="12" r="1.8" />
															<circle cx="12" cy="12" r="1.8" />
															<circle cx="19" cy="12" r="1.8" />
														</svg>
													</summary>
													<div class="kl-more-menu-pop">
														{#if comp.enabled && comp.nav}
															<a href={comp.nav.href} class="kl-more-menu-item no-underline" onclick={closeMoreMenu}>
																Открыть раздел
															</a>
														{/if}
														{#if comp.cores && comp.cores.length > 0}
															<button
																type="button"
																class="kl-more-menu-item"
																onclick={(e) => {
																	closeMoreMenu(e);
																	openCoresModal(comp.id);
																}}
															>
																Управление ядрами
															</button>
														{/if}
														<button
															type="button"
															class="kl-more-menu-item is-danger"
															disabled={busy}
															onclick={(e) => {
																closeMoreMenu(e);
																confirmUninstallId = comp.id;
																uninstallPurgeData = false;
															}}
														>
															Удалить компонент
														</button>
													</div>
												</details>
												<input
													type="checkbox"
													switch
													checked={comp.enabled}
													disabled={busy}
													aria-label={comp.enabled ? `Отключить ${comp.name}` : `Включить ${comp.name}`}
													title={comp.enabled ? 'Отключить' : 'Включить'}
													onchange={() => toggleComp(comp)}
												/>
											</div>
										{/if}
									</div>

									<p class="text-[13px] m-0" style="color: var(--text-muted);">{comp.description}</p>

									{#if comp.lastError}
										<div class="text-[12px] px-3 py-2 rounded-md" style="background: var(--err-soft); color: var(--err);">
											{comp.lastError}
										</div>
									{/if}

									{#if (restartHintByComp[comp.id]?.length ?? 0) > 0}
										{@const updatedEngines = restartHintByComp[comp.id]}
										<div
											class="p-2.5 rounded-md border flex items-center justify-between gap-2 flex-wrap text-[12px]"
											style="background: var(--warn-soft); border-color: color-mix(in srgb, var(--warn) 38%, transparent); color: var(--warn);"
										>
											<span>
												<strong>Перезапустите туннели:</strong>
												{updatedEngines.map((e) => e.toUpperCase()).join(', ')}
												{updatedEngines.length === 1 ? ' обновлено' : ' обновлены'} на диске.
											</span>
											<div class="flex items-center gap-1.5">
												{#if comp.enabled && comp.nav}
													<a href={comp.nav.href} class="kl-btn kl-btn-sm no-underline">Открыть →</a>
												{/if}
												<button type="button" class="kl-btn kl-btn-sm" onclick={() => clearCoreRestartHint(comp.id)}>
													Понятно
												</button>
											</div>
										</div>
									{/if}

									{#if !comp.installed && installWizardId === comp.id && comp.cores && comp.cores.length > 0}
										<div class="p-3 rounded-md border flex flex-col gap-2" style="background: var(--surface-2); border-color: var(--border);">
											<div class="text-[13px] font-semibold">Выберите ядра для установки</div>
											<div class="flex flex-col gap-1.5">
												{#each comp.cores as core (core.engine)}
													<label class="flex items-center justify-between gap-3 p-2 rounded border text-[13px] cursor-pointer" style="border-color: var(--border); background: var(--surface);">
														<span class="flex items-center gap-2">
															<input
																type="checkbox"
																checked={Boolean(selectedArtifacts[core.engine])}
																disabled={busy || core.requiresKeenloomUpdate}
																onchange={(e) => {
																	selectedArtifacts = {
																		...selectedArtifacts,
																		[core.engine]: (e.currentTarget as HTMLInputElement).checked
																	};
																}}
															/>
															<strong class="uppercase">{core.engine}</strong>
															{#if core.latestVersion}
																<span class="mono text-[12px]" style="color: var(--text-muted);">{core.latestVersion}</span>
															{/if}
														</span>
														<span class="mono text-[12px]" style="color: var(--text-faint);">
															{core.sizeBytes ? formatSize(core.sizeBytes) : core.arch}
														</span>
													</label>
													{#if app.coreProgress[core.engine] !== undefined}
														<div class="w-full h-1.5 rounded-full overflow-hidden" style="background: var(--bg-input);">
															<div class="h-full transition-all duration-200" style="width: {app.coreProgress[core.engine]}%; background: var(--accent);"></div>
														</div>
													{/if}
												{/each}
											</div>
											<div class="flex items-center gap-2 mt-1 flex-wrap">
												<button
													type="button"
													class="kl-btn kl-btn-sm kl-btn-primary"
													disabled={busy}
													onclick={() => {
														const chosen = Object.entries(selectedArtifacts)
															.filter(([, checked]) => checked)
															.map(([eng]) => eng);
														void installComp(comp, chosen);
													}}
												>
													{busy ? 'Установка…' : 'Установить'}
												</button>
												<button
													type="button"
													class="kl-btn kl-btn-sm"
													disabled={busy}
													onclick={() => (installWizardId = null)}
												>
													Отмена
												</button>
											</div>
										</div>
									{/if}

									{#if confirmUninstallId === comp.id}
										<div class="p-3 rounded-md border flex flex-col gap-2" style="background: var(--surface-2); border-color: var(--border);">
											<div class="text-[13px] font-medium">Удалить компонент «{comp.name}»?</div>
											<div class="text-[12px]" style="color: var(--text-muted);">
												Процессы будут остановлены, бинарники ядер удалены, а раздел скрыт из меню.
											</div>
											<label class="flex items-center gap-2 text-[12px] cursor-pointer">
												<input type="checkbox" bind:checked={uninstallPurgeData} />
												<span>Также удалить все настройки и данные</span>
											</label>
											<div class="flex items-center gap-2">
												<button
													type="button"
													class="kl-btn kl-btn-sm kl-btn-danger"
													disabled={busy}
													onclick={() => confirmUninstall(comp)}
												>
													{busy ? 'Удаление…' : 'Подтвердить'}
												</button>
												<button
													type="button"
													class="kl-btn kl-btn-sm"
													disabled={busy}
													onclick={() => {
														confirmUninstallId = null;
														uninstallPurgeData = false;
													}}
												>
													Отмена
												</button>
											</div>
										</div>
									{/if}
								</div>

								<div class="pt-2.5 border-t flex items-center justify-between gap-2 flex-wrap text-[12px]" style="border-color: var(--border);">
									{#if !comp.installed}
										<span style="color: var(--text-faint);">Не установлен</span>
										{#if installWizardId !== comp.id}
											<button
												type="button"
												class="kl-btn kl-btn-sm kl-btn-primary"
												disabled={busy}
												onclick={() => openInstallWizard(comp)}
											>
												{busy ? 'Установка…' : 'Установить'}
											</button>
										{/if}
									{:else if comp.cores && comp.cores.length > 0}
										<div class="flex items-center gap-2 min-w-0 flex-wrap">
											<span class="mono truncate" style="color: var(--text-muted);">{formatCoresSummary(comp)}</span>
											{#if coreUpdates > 0}
												<span class="kl-badge kl-badge-warn">Обновление</span>
											{/if}
										</div>
										<button
											type="button"
											class="kl-btn kl-btn-sm {coreUpdates > 0 ? 'kl-btn-primary' : ''}"
											onclick={() => openCoresModal(comp.id)}
										>
											{coreUpdates > 0 ? 'Обновить ядра' : 'Ядра…'}
										</button>
									{:else}
										<span style="color: var(--text-faint);">
											{comp.enabled ? 'Активен' : 'Отключён'}
										</span>
										{#if comp.enabled && comp.nav}
											<a href={comp.nav.href} class="kl-btn kl-btn-sm no-underline">Открыть →</a>
										{/if}
									{/if}
								</div>
							</article>
						{/each}
					</div>
				</div>
			</div>
		</div>

		<!-- TAB 3: ОБНОВЛЕНИЯ -->
		<div
			role="tabpanel"
			id="set-panel-updates"
			aria-labelledby="set-tab-updates"
			hidden={activeTab === 'updates' ? undefined : ('until-found' as unknown as boolean)}
			use:syncBeforeMatch={'updates'}
		>
			<div class="kl-tabpanel-body">
				<div class="flex flex-col gap-4">
					<section class="kl-card p-5 flex flex-col gap-4">
						<div class="flex items-start justify-between gap-3 flex-wrap">
							<div class="flex items-start gap-3 min-w-0">
								<span class="kl-card-icon ok">
									<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
										<path d="M6 3v12" />
										<circle cx="18" cy="6" r="3" />
										<circle cx="6" cy="18" r="3" />
										<path d="M18 9a9 9 0 0 1-9 9" />
									</svg>
								</span>
								<div class="min-w-0">
									<h2 class="text-[16px] font-semibold m-0">Обновление keenloom</h2>
									<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">
										Выберите <span class="mono">main</span> для стабильного релиза или ветку (<span class="mono">dev</span> и др.) для тестирования.
									</p>
								</div>
							</div>

							<button type="button" class="kl-btn kl-btn-sm flex-none" disabled={loadingBranches} onclick={loadBranches}>
								{loadingBranches ? 'Загрузка…' : 'Обновить список'}
							</button>
						</div>

						<div class="pt-3.5 border-t flex flex-col gap-2" style="border-color: var(--border);">
							<div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2 sm:gap-4">
								<label for="selBranch" class="min-w-0">
									<div class="text-[14px] font-medium">Ветка обновлений</div>
									{#if branchesErr}
										<div class="text-[12px]" style="color: var(--warn);">{branchesErr}</div>
									{:else if selectedBranchMeta}
										<div class="flex items-center gap-2 flex-wrap text-[12px] mt-0.5">
											<span
												class="kl-status-dot"
												class:up={selectedBranchMeta.hasBuild}
												class:warn={!selectedBranchMeta.hasBuild}
											></span>
											<span style="color: var(--text-muted);">
												{selectedBranchMeta.hasBuild ? 'Сборка готова' : 'Сборка ещё не опубликована'}
											</span>
											{#if selectedBranchMeta.commit}
												<span class="mono" style="color: var(--text-faint);">· {selectedBranchMeta.commit}</span>
											{/if}
											{#if selectedBranchMeta.tag}
												<span class="mono" style="color: var(--text-faint);">· {selectedBranchMeta.tag}</span>
											{/if}
										</div>
									{:else}
										<div class="text-[12px]" style="color: var(--text-muted);">Канал получения обновлений</div>
									{/if}
								</label>

								<select
									id="selBranch"
									name="updateBranch"
									class="kl-select mono flex-none sm:max-w-[340px]"
									bind:value={selectedBranch}
									onchange={() => {
										updInfo = null;
										updErr = '';
									}}
								>
									{#if branches.length === 0}
										<option value="main">main — стабильный релиз (OPKG)</option>
										<option value="dev">dev — тестовая ветка</option>
										{#if selectedBranch && selectedBranch !== 'main' && selectedBranch !== 'dev'}
											<option value={selectedBranch}>{selectedBranch}</option>
										{/if}
									{:else}
										{#each branches as b (b.name)}
											<option value={b.name}>
												{b.name}{b.name === 'main' ? ' — стабильный релиз (OPKG)' : b.hasBuild ? ` — сборка готова (${b.commit || b.tag})` : ' — нет сборки'}
											</option>
										{/each}
									{/if}
								</select>
							</div>
						</div>

						{#if updErr}
							<div class="text-[13px] px-3 py-2 rounded-md" style="background: var(--err-soft); color: var(--err);">
								{updErr}
							</div>
						{/if}

						{#if updInfo}
							<div class="p-3.5 rounded-md border text-[13px] flex flex-col gap-1.5" style="background: var(--surface-2); border-color: var(--border);">
								<div class="flex items-center justify-between flex-wrap gap-2">
									<div class="flex items-center gap-2 min-w-0">
										<span
											class="kl-status-dot"
											class:up={!updInfo.updateAvailable}
											class:warn={updInfo.updateAvailable}
										></span>
										<span class="font-semibold">
											Ветка: <span class="mono">{updInfo.branch}</span>
										</span>
										<span class="text-[12px]" style="color: var(--text-faint);">
											· {updInfo.source === 'feed' ? 'OPKG Feed' : 'GitHub Branch'}
										</span>
									</div>
									<span class="text-[12px] font-medium" style="color: {updInfo.updateAvailable ? 'var(--warn)' : 'var(--ok)'};">
										{updInfo.updateAvailable ? 'Доступна новая сборка' : 'Совпадает с текущей'}
									</span>
								</div>
								<div class="mono text-[12px]" style="color: var(--text-muted);">
									Текущая: {updInfo.currentVersion}{updInfo.currentCommit ? ` (${updInfo.currentCommit})` : ''}
									<span class="mx-1.5" style="color: var(--text-faint);">·</span>
									В ветке: <span style="color: var(--text);">{updInfo.latestVersion}{updInfo.latestCommit ? ` (${updInfo.latestCommit})` : ''}</span>
									<span class="mx-1.5" style="color: var(--text-faint);">·</span>
									{updInfo.arch} · {formatSize(updInfo.size)}
								</div>
							</div>
						{/if}

						{#if applyingUpd || updStage}
							<div class="flex flex-col gap-1.5">
								<div class="w-full h-2 rounded-full overflow-hidden" style="background: var(--bg-input); border: 1px solid var(--border);">
									<div
										class="h-full transition-all duration-300"
										style="width: {updProgress}%; background: var(--accent);"
									></div>
								</div>
								<div class="text-[13px] flex items-center justify-between" style="color: var(--text-muted);">
									<span>{updStage}</span>
									<span class="mono tabular">{updProgress}%</span>
								</div>
							</div>
						{/if}

						<div class="pt-3.5 border-t flex items-center justify-between gap-2 flex-wrap" style="border-color: var(--border);">
							<div class="flex items-center gap-2 flex-wrap">
								<button type="button" class="kl-btn kl-btn-sm" disabled={checkingUpd || applyingUpd} onclick={checkUpdate}>
									{checkingUpd ? 'Проверка…' : `Проверить (${effectiveBranch})`}
								</button>
								<button type="button" class="kl-btn kl-btn-sm" onclick={openChangelog}>
									Список изменений
								</button>
							</div>
							{#if updInfo}
								<button
									type="button"
									class="kl-btn kl-btn-sm kl-btn-primary"
									disabled={applyingUpd}
									onclick={() => applyUpdate(!updInfo?.updateAvailable)}
								>
									{#if applyingUpd}
										Установка…
									{:else if updInfo.updateAvailable}
										Установить {updInfo.latestVersion}
									{:else}
										Переустановить ({updInfo.latestVersion})
									{/if}
								</button>
							{/if}
						</div>
					</section>
				</div>
			</div>
		</div>

		<!-- TAB 3: ДОСТУП -->
		<div
			role="tabpanel"
			id="set-panel-access"
			aria-labelledby="set-tab-access"
			hidden={activeTab === 'access' ? undefined : ('until-found' as unknown as boolean)}
			use:syncBeforeMatch={'access'}
		>
			<div class="kl-tabpanel-body">
				<div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
					<form onsubmit={saveSettings} class="kl-card p-5 flex flex-col gap-4">
						<div class="flex items-start gap-3">
							<span class="kl-card-icon">
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
									<rect x="3" y="11" width="18" height="11" rx="2" />
									<path d="M7 11V7a5 5 0 0 1 10 0v4" />
								</svg>
							</span>
<div>
								<h2 class="text-[16px] font-semibold m-0">Веб-интерфейс</h2>
								<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">Порт веб-панели на роутере.</p>
							</div>
						</div>

						<div class="flex flex-col gap-1.5">
							<label for="listenPort" class="kl-label">Порт Web UI</label>
							<input id="listenPort" class="kl-input mono" type="number" min="1024" max="65535" bind:value={listenPort} required />
							<span class="kl-hint">По умолчанию 7780</span>
						</div>

						{#if restartNote}
							<div class="text-[13px] px-3 py-2 rounded-md" style="background: var(--warn-soft); color: var(--warn);">
								Порт изменён — выполните перезапуск службы на вкладке «Общие».
							</div>
						{/if}

						<div class="flex justify-end">
							<button type="submit" class="kl-btn kl-btn-primary" disabled={saving}>
								{saving ? 'Сохранение…' : 'Сохранить порт'}
							</button>
						</div>
					</form>

					<div class="kl-card p-5 flex flex-col gap-4">
						<div class="flex items-start gap-3">
							<span class="kl-card-icon ok">
								<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
									<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
								</svg>
							</span>
<div>
								<h2 class="text-[16px] font-semibold m-0">Авторизация KeeneticOS</h2>
								<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">
									Вход выполняется по логину и паролю администратора роутера Keenetic.
								</p>
							</div>
						</div>

						<div class="p-3.5 rounded-md border text-[13px]" style="background: var(--surface-2); border-color: var(--border);">
							<div class="font-semibold">Текущая сессия: <span class="mono">{app.auth.login ?? 'admin'}</span></div>
							<div class="mono mt-1" style="color: var(--text-muted);">
								Режим: {app.auth.devMode ? 'dev-no-auth' : 'HttpOnly Cookie (24ч)'}
							</div>
						</div>

						{#if !app.auth.devMode}
<div>
								<button type="button" class="kl-btn kl-btn-danger" onclick={() => app.logout()}>
									Выйти из сессии
								</button>
							</div>
						{/if}
					</div>
				</div>
			</div>
		</div>

		<!-- TAB 4: СИСТЕМА -->
		<div
			role="tabpanel"
			id="set-panel-system"
			aria-labelledby="set-tab-system"
			hidden={activeTab === 'system' ? undefined : ('until-found' as unknown as boolean)}
			use:syncBeforeMatch={'system'}
		>
			<div class="kl-tabpanel-body flex flex-col gap-4">
				<div class="kl-card overflow-hidden">
					<div class="px-4 py-3.5 border-b flex items-center justify-between flex-wrap gap-2" style="border-color: var(--border);">
<div>
							<h2 class="text-[16px] font-semibold m-0">Диагностика окружения KeeneticOS / Entware</h2>
							<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">Параметры роутера, архитектуры, памяти и сборки keenloom для баг-репортов.</p>
						</div>
						<div class="flex items-center gap-1.5 flex-wrap">
							<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={copySystemInfoForIssue}>
								Копировать для Issue
							</button>
							<a href="/api/system/diagnostics/logs" download class="kl-btn kl-btn-sm no-underline">
								Скачать логи
							</a>
							<button type="button" class="kl-btn kl-btn-sm" onclick={openServiceLogs}>
								Лог службы
							</button>
							<button type="button" class="kl-btn kl-btn-sm" onclick={() => app.refreshSystemInfo()}>
								Обновить
							</button>
						</div>
					</div>
					<div class="kl-table-wrap">
						<table class="kl-table">
							<tbody>
								<tr>
									<td style="color: var(--text-muted); width: 38%;">Модель роутера</td>
									<td><strong>{app.systemInfo?.router?.model || app.systemInfo?.hostname || '—'}</strong></td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Версия KeeneticOS</td>
									<td class="mono">{app.systemInfo?.router?.release || '—'}</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Ядро Linux</td>
									<td class="mono">{app.systemInfo?.kernelRelease || '—'}</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Архитектура Entware / Go</td>
									<td class="mono">
										{app.systemInfo?.entwareArch || app.systemInfo?.router?.arch || '—'} ({app.systemInfo?.goOS ?? '—'}/{app.systemInfo?.goArch ?? '—'})
									</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Версия / Коммит keenloom</td>
									<td class="mono">
										{app.systemInfo?.version ?? '—'} · {app.systemInfo?.commit ?? '—'} · ветка {app.systemInfo?.updateBranch || 'main'} ({app.systemInfo?.buildDate ?? '—'})
									</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Память (RAM)</td>
									<td class="mono">
										{#if app.systemInfo?.memTotalMB}
											свободно {app.systemInfo.memFreeMB} / {app.systemInfo.memTotalMB} МБ · keenloom {app.systemInfo.appAllocMB} МБ
										{:else}
											keenloom {app.systemInfo?.appAllocMB ?? 0} МБ
										{/if}
									</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Компоненты и ядра</td>
									<td class="mono">{componentsSummary()}</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Связь с роутером</td>
									<td>
										<span class="kl-badge {app.systemInfo?.ndmsReady ? 'kl-badge-ok' : 'kl-badge-warn'}">
											{app.systemInfo?.ndmsReady ? `${app.systemInfo.router.transportMode.toUpperCase()} · OK` : 'Офлайн'}
										</span>
									</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Правила межсетевого экрана</td>
									<td>
										<span class="kl-badge {app.systemInfo?.hooksInstalled ? 'kl-badge-ok' : 'kl-badge-warn'}">
											{app.systemInfo?.hooksInstalled ? 'Установлены' : 'Не установлены'}
										</span>
									</td>
								</tr>
								<tr>
									<td style="color: var(--text-muted);">Время работы службы</td>
									<td class="mono">{app.systemInfo ? formatUptime(app.systemInfo.uptimeSec) : '—'}</td>
								</tr>
							</tbody>
						</table>
					</div>
				</div>

				<!-- Потребление CPU и RAM всего стека keenloom -->
				<div class="kl-card overflow-hidden">
					<div class="px-4 py-3.5 border-b flex items-center justify-between flex-wrap gap-2" style="border-color: var(--border);">
<div>
							<h2 class="text-[16px] font-semibold m-0">Потребление ресурсов keenloom</h2>
							<p class="text-[13px] m-0 mt-0.5" style="color: var(--text-muted);">
								Суммарная нагрузка CPU и RAM (VmRSS) панели управления и всех запущенных модулей, серверов и клиентов.
							</p>
						</div>
						<div class="flex items-center gap-2 flex-wrap">
							<label class="text-[12px] flex items-center gap-1.5 cursor-pointer select-none" style="color: var(--text-muted);">
								<input
									type="checkbox"
									bind:checked={resourcesAuto}
									onchange={() => syncResourcesPolling()}
								/>
								Авто (3 с)
							</label>
							<button
								type="button"
								class="kl-btn kl-btn-sm"
								disabled={resourcesLoading}
								onclick={() => loadResources(false)}
							>
								{resourcesLoading ? 'Замер…' : 'Обновить'}
							</button>
						</div>
					</div>

					<div class="p-4 flex flex-col gap-4">
						<div class="grid grid-cols-1 md:grid-cols-2 gap-3.5">
							<!-- CPU Card -->
							<div class="p-3.5 rounded-lg border flex flex-col gap-2" style="background: var(--surface-2); border-color: var(--border);">
								<div class="flex items-baseline justify-between gap-2 flex-wrap">
									<span class="text-[13px] font-semibold">Процессор (CPU)</span>
									<span class="mono text-[13px] tabular">
										<strong style="color: var(--accent);">keenloom {resources ? resources.keenloomCpuPct.toFixed(1) : '—'}%</strong>
										<span style="color: var(--text-muted);"> / роутер {resources ? resources.routerCpuPct.toFixed(1) : '—'}%</span>
									</span>
								</div>
								<div class="relative w-full h-2.5 rounded-full overflow-hidden" style="background: var(--bg-input); border: 1px solid var(--border);">
									<div
										class="absolute inset-y-0 left-0 transition-all duration-300"
										style="width: {pctWidth(resources?.routerCpuPct ?? 0)}; background: var(--text-faint); opacity: 0.35;"
									></div>
									<div
										class="absolute inset-y-0 left-0 transition-all duration-300"
										style="width: {pctWidth(resources?.keenloomCpuPct ?? 0)}; background: var(--accent);"
									></div>
								</div>
								<div class="flex items-center justify-between text-[12px] mono flex-wrap gap-1" style="color: var(--text-muted);">
									<span>Ядер: {resources?.cpuCores ?? '—'}</span>
									{#if resources?.loadAvg && resources.loadAvg.length >= 3}
										<span>Load Avg: {resources.loadAvg.map((x) => x.toFixed(2)).join(' · ')}</span>
									{/if}
								</div>
							</div>

							<!-- RAM Card -->
							<div class="p-3.5 rounded-lg border flex flex-col gap-2" style="background: var(--surface-2); border-color: var(--border);">
								<div class="flex items-baseline justify-between gap-2 flex-wrap">
									<span class="text-[13px] font-semibold">Память (RAM · VmRSS)</span>
									<span class="mono text-[13px] tabular">
										<strong style="color: var(--ok);">keenloom {resources ? resources.keenloomRssMb.toFixed(1) : '—'} МБ</strong>
										{#if resources && resources.memTotalMb > 0}
											<span style="color: var(--text-muted);"> ({resources.keenloomRssPct.toFixed(1)}%)</span>
										{/if}
									</span>
								</div>
								<div class="relative w-full h-2.5 rounded-full overflow-hidden" style="background: var(--bg-input); border: 1px solid var(--border);">
									<div
										class="absolute inset-y-0 left-0 transition-all duration-300"
										style="width: {pctWidth(routerMemPct(resources))}; background: var(--text-faint); opacity: 0.35;"
									></div>
									<div
										class="absolute inset-y-0 left-0 transition-all duration-300"
										style="width: {pctWidth(resources?.keenloomRssPct ?? 0)}; background: var(--ok);"
									></div>
								</div>
								<div class="flex items-center justify-between text-[12px] mono flex-wrap gap-1" style="color: var(--text-muted);">
									{#if resources && resources.memTotalMb > 0}
										<span>Занято: {Math.round(resources.memUsedMb)} / {Math.round(resources.memTotalMb)} МБ</span>
										<span>Свободно: {Math.round(resources.memFreeMb)} МБ</span>
									{:else}
										<span>Системная память: н/д</span>
									{/if}
								</div>
							</div>
						</div>

						{#if resources && resources.processes.length > 0}
							<div class="kl-table-wrap rounded-md border" style="border-color: var(--border);">
								<table class="kl-table">
									<thead>
										<tr>
											<th>Процесс</th>
											<th>Модуль</th>
											<th class="text-right">PID</th>
											<th class="text-right">CPU</th>
											<th class="text-right">RAM (RSS)</th>
										</tr>
									</thead>
									<tbody>
										{#each resources.processes as proc (proc.pid)}
											<tr>
												<td>
													<div class="flex items-center gap-2 flex-wrap">
														<span class="font-medium">{proc.name}</span>
														<span class="kl-badge">{roleBadge(proc.role)}</span>
													</div>
												</td>
												<td class="mono text-[12px]" style="color: var(--text-muted);">{proc.component}</td>
												<td class="mono text-right tabular" style="color: var(--text-muted);">{proc.pid}</td>
												<td class="mono text-right tabular">{proc.cpuPct.toFixed(1)}%</td>
												<td class="mono text-right tabular">{proc.rssMb.toFixed(1)} МБ</td>
											</tr>
										{/each}
										<tr style="background: var(--surface-2);">
											<td colspan="3" class="font-semibold">Всего keenloom ({resources.processes.length})</td>
											<td class="mono text-right tabular font-semibold" style="color: var(--accent);">
												{resources.keenloomCpuPct.toFixed(1)}%
											</td>
											<td class="mono text-right tabular font-semibold" style="color: var(--ok);">
												{resources.keenloomRssMb.toFixed(1)} МБ
											</td>
										</tr>
									</tbody>
								</table>
							</div>
						{/if}
						{#if app.isComponentActive('hub')}
							<p class="text-[12px] m-0" style="color: var(--text-muted);">
								Модуль «Хаб» использует нативный WireGuard ядра KeeneticOS и не запускает отдельных процессов — его служебные запросы уже учтены в основном процессе keenloom.
							</p>
						{/if}
					</div>
				</div>
			</div>
		</div>
	</div>
</div>

<!-- Live Service Log Modal -->
<dialog
	bind:this={svcLogDlg}
	closedby="any"
	aria-labelledby="svcLogTitle"
	class="kl-dialog"
	style="width: min(700px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === svcLogDlg) svcLogDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2 min-w-0">
			<h2 id="svcLogTitle" class="text-[16px] font-bold m-0 truncate">Лог службы keenloom</h2>
			<span class="kl-badge mono">tmpfs · ≤ 512 КБ</span>
		</div>
		<button type="button" class="kl-icon-btn" onclick={() => svcLogDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<div class="p-0">
		<pre
			bind:this={svcLogPreEl}
			class="mono text-[13px] leading-relaxed p-4 overflow-auto max-h-[400px] m-0 whitespace-pre-wrap break-all"
			style="background: var(--bg-code); color: var(--text-muted);"
		>{svcLogLoading && svcLogLines.length === 0 ? 'Загрузка…' : svcLogLines.length ? svcLogLines.join('\n') : 'Лог службы пока пуст.'}</pre>
	</div>
	<div class="px-5 py-3 border-t flex items-center justify-between gap-2" style="background: var(--surface-2); border-color: var(--border);">
		<div class="flex items-center gap-2">
			<button type="button" class="kl-btn kl-btn-sm" disabled={svcLogLoading} onclick={refreshServiceLogs}>Обновить</button>
			<button type="button" class="kl-btn kl-btn-sm" onclick={copyServiceLogs}>Копировать</button>
			<a href="/api/system/diagnostics/logs" download class="kl-btn kl-btn-sm no-underline">Скачать диагностику</a>
		</div>
		<button type="button" class="kl-btn kl-btn-primary kl-btn-sm" onclick={() => svcLogDlg?.close()}>Закрыть</button>
	</div>
</dialog>

<!-- Changelog Modal -->
<dialog
	bind:this={changelogDlg}
	closedby="any"
	aria-labelledby="changelogTitle"
	class="kl-dialog"
	style="width: min(720px, calc(100vw - 24px));"
	onclick={(e) => { if (e.target === changelogDlg) changelogDlg?.close(); }}
>
	<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
		<div class="flex items-center gap-2 min-w-0">
			<h2 id="changelogTitle" class="text-[16px] font-bold m-0 truncate">Список изменений</h2>
			{#if changelogBranch}
				<span class="kl-badge mono">{changelogBranch}</span>
			{/if}
		</div>
		<button type="button" class="kl-icon-btn" onclick={() => changelogDlg?.close()} aria-label="Закрыть">✕</button>
	</div>
	<div class="kl-dialog-scroll p-5 flex flex-col gap-5 max-h-[65dvh] overflow-y-auto text-[13.5px] leading-relaxed">
		{#if changelogLoading && parsedChangelog.length === 0}
			<div style="color: var(--text-muted);">Загрузка истории изменений…</div>
		{:else if changelogErr}
			<div class="px-3.5 py-2.5 rounded-md" style="background: var(--err-soft); color: var(--err);">
				{changelogErr}
			</div>
		{:else if parsedChangelog.length === 0}
			<div style="color: var(--text-muted);">История изменений пуста.</div>
		{:else}
			{#each parsedChangelog as sec (sec.heading)}
				<section class="flex flex-col gap-2.5 pb-4 border-b last:border-b-0 last:pb-0" style="border-color: var(--border);">
					<h3 class="text-[15px] font-bold m-0 flex items-center gap-2">
						<span>{sec.heading}</span>
					</h3>
					{#each sec.paragraphs as para}
						<p class="m-0" style="color: var(--text-muted);">
							{#each tokenizeMdInline(para) as tok}
								{#if tok.kind === 'bold'}<strong style="color: var(--text);">{tok.text}</strong>{:else if tok.kind === 'code'}<code class="mono px-1 py-0.5 rounded text-[12px]" style="background: var(--surface-2); color: var(--text);">{tok.text}</code>{:else if tok.kind === 'link' && tok.href}<a href={tok.href} target="_blank" rel="noopener noreferrer" class="underline" style="color: var(--accent);">{tok.text}</a>{:else}{tok.text}{/if}
							{/each}
						</p>
					{/each}
					{#if sec.items.length > 0}
						<ul class="m-0 pl-4 flex flex-col gap-1.5" style="color: var(--text-muted);">
							{#each sec.items as item}
								<li>
									{#each tokenizeMdInline(item) as tok}
										{#if tok.kind === 'bold'}<strong style="color: var(--text);">{tok.text}</strong>{:else if tok.kind === 'code'}<code class="mono px-1 py-0.5 rounded text-[12px]" style="background: var(--surface-2); color: var(--text);">{tok.text}</code>{:else if tok.kind === 'link' && tok.href}<a href={tok.href} target="_blank" rel="noopener noreferrer" class="underline" style="color: var(--accent);">{tok.text}</a>{:else}{tok.text}{/if}
									{/each}
								</li>
							{/each}
						</ul>
					{/if}
					{#each sec.groups as grp (grp.title)}
						<div class="flex flex-col gap-1.5">
							<div class="text-[13px] font-semibold" style="color: var(--text);">{grp.title}</div>
							{#each grp.paragraphs as para}
								<p class="m-0" style="color: var(--text-muted);">
									{#each tokenizeMdInline(para) as tok}
										{#if tok.kind === 'bold'}<strong style="color: var(--text);">{tok.text}</strong>{:else if tok.kind === 'code'}<code class="mono px-1 py-0.5 rounded text-[12px]" style="background: var(--surface-2); color: var(--text);">{tok.text}</code>{:else if tok.kind === 'link' && tok.href}<a href={tok.href} target="_blank" rel="noopener noreferrer" class="underline" style="color: var(--accent);">{tok.text}</a>{:else}{tok.text}{/if}
									{/each}
								</p>
							{/each}
							{#if grp.items.length > 0}
								<ul class="m-0 pl-4 flex flex-col gap-1.5" style="color: var(--text-muted);">
									{#each grp.items as item}
										<li>
											{#each tokenizeMdInline(item) as tok}
												{#if tok.kind === 'bold'}<strong style="color: var(--text);">{tok.text}</strong>{:else if tok.kind === 'code'}<code class="mono px-1 py-0.5 rounded text-[12px]" style="background: var(--surface-2); color: var(--text);">{tok.text}</code>{:else if tok.kind === 'link' && tok.href}<a href={tok.href} target="_blank" rel="noopener noreferrer" class="underline" style="color: var(--accent);">{tok.text}</a>{:else}{tok.text}{/if}
											{/each}
										</li>
									{/each}
								</ul>
							{/if}
						</div>
					{/each}
				</section>
			{/each}
		{/if}
	</div>
	<div class="px-5 py-3 border-t flex items-center justify-between gap-2 flex-wrap" style="background: var(--surface-2); border-color: var(--border);">
<div>
			{#if updInfo?.updateAvailable && updInfo.branch === effectiveBranch}
				<button
					type="button"
					class="kl-btn kl-btn-primary kl-btn-sm"
					disabled={applyingUpd}
					onclick={() => {
						changelogDlg?.close();
						void applyUpdate(false);
					}}
				>
					Обновить keenloom до {updInfo.latestVersion}
				</button>
			{/if}
		</div>
		<button type="button" class="kl-btn kl-btn-sm" onclick={() => changelogDlg?.close()}>Закрыть</button>
	</div>
</dialog>

<!-- Component Cores Modal -->
<dialog
	bind:this={coresDlg}
	closedby="any"
	aria-labelledby="coresDlgTitle"
	class="kl-dialog"
	style="width: min(560px, calc(100vw - 24px)); overflow: visible;"
	onclick={(e) => { if (e.target === coresDlg) coresDlg?.close(); }}
>
	{#if coresDlgComp}
		<div class="px-5 py-3.5 border-b flex items-center justify-between gap-2" style="border-color: var(--border);">
			<div class="min-w-0">
				<h2 id="coresDlgTitle" class="text-[16px] font-bold m-0 truncate">Ядра «{coresDlgComp.name}»</h2>
				<div class="text-[12px]" style="color: var(--text-muted);">
					Установка, обновление и ручная загрузка архивов .tar.gz
				</div>
			</div>
			<button type="button" class="kl-icon-btn" onclick={() => coresDlg?.close()} aria-label="Закрыть">✕</button>
		</div>

		<div class="p-5 flex flex-col">
			{#each coresDlgComp.cores ?? [] as core, idx (core.engine)}
				{@const artKey = `${coresDlgComp.id}:${core.engine}`}
				{@const artBusy = busyArtifactKey === artKey}
				{@const pct = app.coreProgress[core.engine]}
				<div class="flex flex-col gap-2 {idx > 0 ? 'pt-3.5 mt-3.5 border-t' : ''}" style="border-color: var(--border);">
					<div class="flex items-center justify-between gap-3">
						<div class="min-w-0 flex-1">
							<div class="flex items-center gap-2 min-w-0 flex-wrap">
								<span
									class="kl-status-dot"
									class:up={core.installed && !core.updateAvailable && !core.requiresKeenloomUpdate}
									class:warn={core.updateAvailable || core.requiresKeenloomUpdate}
								></span>
								<strong class="uppercase text-[14px]">{core.engine}</strong>
								{#if core.requiresKeenloomUpdate}
									<span class="kl-badge kl-badge-warn">Нужен Keenloom ≥ {core.minKeenloomVersion}</span>
								{:else if core.installed && core.updateAvailable && core.latestVersion}
									<span class="kl-badge kl-badge-warn mono">→ {core.latestVersion}</span>
								{/if}
							</div>
							<div class="text-[12px] mono mt-0.5 pl-[17px] truncate" style="color: var(--text-muted);">
								{core.installed ? (core.version || 'Установлено') : 'Не установлено'} · {core.sizeBytes ? formatSize(core.sizeBytes) : core.arch}
							</div>
						</div>

						<div class="flex items-center gap-1.5 flex-none">
							<button
								type="button"
								class="kl-btn kl-btn-sm {!core.installed || core.updateAvailable ? 'kl-btn-primary' : ''}"
								disabled={artBusy || core.requiresKeenloomUpdate}
								onclick={() => installArtifact(coresDlgComp, core.engine)}
							>
								{#if artBusy}
									Установка…
								{:else if !core.installed}
									Установить
								{:else if core.updateAvailable}
									Обновить
								{:else}
									Переустановить
								{/if}
							</button>
							<details class="kl-more-menu">
								<summary aria-label="Действия с ядром {core.engine}" title="Действия">
									<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
										<circle cx="5" cy="12" r="1.8" />
										<circle cx="12" cy="12" r="1.8" />
										<circle cx="19" cy="12" r="1.8" />
									</svg>
								</summary>
								<div class="kl-more-menu-pop">
									{#if core.installed && core.updateAvailable}
										<button
											type="button"
											class="kl-more-menu-item"
											disabled={artBusy || core.requiresKeenloomUpdate}
											onclick={(e) => {
												closeMoreMenu(e);
												void installArtifact(coresDlgComp, core.engine);
											}}
										>
											Переустановить
										</button>
									{/if}
									<label class="kl-more-menu-item">
										Загрузить .tar.gz…
										<input
											type="file"
											accept=".tar.gz,.tgz"
											class="hidden"
											disabled={artBusy}
											onchange={(e) => {
												closeMoreMenu(e);
												void uploadArtifact(coresDlgComp, core.engine, e);
											}}
										/>
									</label>
									{#if core.installed}
										<button
											type="button"
											class="kl-more-menu-item is-danger"
											disabled={artBusy}
											onclick={(e) => {
												closeMoreMenu(e);
												void deleteArtifact(coresDlgComp, core.engine);
											}}
										>
											Удалить ядро
										</button>
									{/if}
								</div>
							</details>
						</div>
					</div>

					{#if pct !== undefined}
						<div class="flex flex-col gap-1">
							<div class="w-full h-1.5 rounded-full overflow-hidden" style="background: var(--bg-input);">
								<div class="h-full transition-all duration-200" style="width: {pct}%; background: var(--accent);"></div>
							</div>
							<div class="text-[11px] mono" style="color: var(--text-muted);">Загрузка: {pct}%</div>
						</div>
					{/if}
				</div>
			{/each}

			{#if (restartHintByComp[coresDlgComp.id]?.length ?? 0) > 0}
				{@const updatedEngines = restartHintByComp[coresDlgComp.id]}
				<div
					class="mt-4 p-3 rounded-md border flex items-center justify-between gap-2 flex-wrap text-[12px]"
					style="background: var(--warn-soft); border-color: color-mix(in srgb, var(--warn) 38%, transparent); color: var(--warn);"
				>
					<span>
						<strong>Перезапустите запущенные туннели и серверы:</strong>
						{updatedEngines.map((e) => e.toUpperCase()).join(', ')}
						{updatedEngines.length === 1 ? ' обновлено' : ' обновлены'} на диске.
					</span>
					<button type="button" class="kl-btn kl-btn-sm" onclick={() => clearCoreRestartHint(coresDlgComp.id)}>
						Понятно
					</button>
				</div>
			{/if}
		</div>
	{/if}
</dialog>
