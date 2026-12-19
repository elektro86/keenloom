<script lang="ts">
	import { api } from '$lib/api';
	import type { ResourceRecording } from '$lib/api/system';
	import MoreMenu from '$lib/components/ui/MoreMenu.svelte';
	import { ui } from '$lib/ui.svelte';
	import { getErrorMessage } from '$lib/utils/errors';
	import { formatBytes } from '$lib/utils/format';

	let report = $state.raw<ResourceRecording | null>(null);
	let busy = $state(false);
	let error = $state('');
	const roles: Record<string, string> = { daemon: 'Панель', client: 'Клиент', server: 'Сервер' };

	async function update(action?: 'start' | 'stop' | 'clear') {
		if (busy) return;
		busy = true;
		error = '';
		try {
			report = await api.recording(action);
		} catch (e) {
			error = getErrorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function clearReport() {
		if (await ui.confirm({
			title: 'Удалить отчёт о нагрузке?',
			message: 'Все замеры этого сеанса исчезнут из памяти роутера. Скачанный файл останется у вас.',
			confirmLabel: 'Удалить',
			danger: true
		})) await update('clear');
	}
</script>

<details class="kl-card p-5" ontoggle={(event) => {
	if (event.currentTarget.open) void update();
}}>
	<summary class="cursor-pointer font-semibold">Сбор данных для разработчиков</summary>
	<div class="flex flex-col gap-3 mt-3">
		<p class="text-muted m-0">
			Включайте по просьбе разработчика. Роутер будет измерять нагрузку раз в минуту в течение суток, даже если закрыть панель.
			Данные хранятся только в оперативной памяти и исчезнут при перезапуске службы.
		</p>
		<div class="flex flex-wrap gap-2 items-center">
			{#if report}
				<strong aria-live="polite">
					{report.active ? 'Сбор идёт' : report.started ? 'Сбор остановлен' : 'Сбор выключен'}
				</strong>
				{#if !report.started}
					<button type="button" class="kl-btn kl-btn-sm" disabled={busy} onclick={() => update('start')}>Начать сбор</button>
				{:else}
					{#if report.active}
						<button type="button" class="kl-btn kl-btn-sm" disabled={busy} onclick={() => update('stop')}>Остановить сбор</button>
					{/if}
					<a class="kl-btn kl-btn-sm no-underline" href="/api/system/recording/report" download>Скачать отчёт JSON</a>
				{/if}
			{/if}
			<button type="button" class="kl-btn kl-btn-sm" disabled={busy} onclick={() => update()}>
				{busy ? 'Загрузка…' : 'Обновить'}
			</button>
			{#if report?.started && !report.active}
				<MoreMenu label="Действия с отчётом">
					{#snippet children(close)}
						<button type="button" class="kl-more-menu-item is-danger" disabled={busy}
							onclick={() => { close(); void clearReport(); }}>Удалить отчёт</button>
					{/snippet}
				</MoreMenu>
			{/if}
		</div>
		{#if error}
			<p role="alert" class="text-err m-0">{error} Обновите данные.</p>
		{/if}
		{#if report?.started}
			<p class="m-0">Начало — {new Date(report.started * 1000).toLocaleString('ru-RU')}. Замеров — {report.samples}.
				{#if !report.active}Для нового сеанса удалите отчёт через меню «…».{/if}
			</p>
			<p class="m-0">Сохранений в /opt — {report.storage.writes} ({formatBytes(report.storage.bytes)}).
				Пропущено повторов — {report.storage.skipped}. Ошибок — {report.storage.errors}.</p>
			<p class="text-muted m-0">Учтены только сохранения через общую функцию Keenloom. По этим данным нельзя определить износ накопителя.</p>
			<p class="m-0">Память объектов Go — {formatBytes(report.runtime.heapBytes)}.
				Возвращено системе — {formatBytes(report.runtime.releasedBytes)}.
				Задач Go — {report.runtime.goroutines}. Очисток памяти с запуска службы — {report.runtime.gc}
				({report.runtime.gcSeconds.toFixed(2)} с процессорного времени).</p>
			{#if report.processes?.length}
				<h3 class="font-semibold m-0">Среднее и максимум за сеанс</h3>
				<div class="kl-table-wrap">
					<table class="kl-table">
						<thead><tr><th>Процесс</th><th>Замеры</th><th>Процессор, %</th><th>Память, МБ</th></tr></thead>
						<tbody>
							{#each report.processes as p}
								<tr>
									<td>{roles[p.role] ?? 'Процесс'} · {p.pid}</td><td>{p.samples}</td>
									<td>{p.cpuSamples ? p.meanCpu.toFixed(1) + ' / ' + p.peakCpu.toFixed(1) : '—'}</td>
									<td>{p.meanRss.toFixed(1)} / {p.peakRss.toFixed(1)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				{#if report.truncated}<p class="m-0">В таблице показаны первые 64 процесса. Общая нагрузка учитывает остальные процессы Keenloom.</p>{/if}
			{/if}
			{#if report.points?.length}
				<h3 class="font-semibold m-0">Последние замеры Keenloom</h3>
				<div class="kl-table-wrap">
					<table class="kl-table">
						<thead><tr><th>Время</th><th>Процессор, %</th><th>Память, МБ</th><th>Доступно на роутере, МБ</th></tr></thead>
						<tbody>
							{#each report.points as point}
								<tr>
									<td>{new Date(point.at * 1000).toLocaleTimeString('ru-RU')}</td>
									<td>{point.cpu.toFixed(1)}</td><td>{point.rss.toFixed(1)}</td><td>{point.available.toFixed(1)}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<p class="text-muted m-0">Вся история доступна в отчёте. Названия туннелей и журналы в него не входят.</p>
			{:else if report.active}
				<p class="text-muted m-0">Первый замер появится через минуту. Нажмите «Обновить», чтобы увидеть его.</p>
			{/if}
		{/if}
	</div>
</details>
