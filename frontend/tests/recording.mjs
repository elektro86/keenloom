import { expect } from '@playwright/test';

export async function checkRecording(page, base = 'http://panel.test') {
	let active = false;
	let started = 0;
	let requests = 0;
	await page.route('**/api/system/recording**', route => {
		const path = new URL(route.request().url()).pathname;
		if (++requests === 1) return route.fulfill({ status: 503, json: { error: 'Ошибка чтения' } });
		if (path.endsWith('/start')) { started = 1700000000; active = true; }
		if (path.endsWith('/stop')) active = false;
		if (path.endsWith('/clear')) started = 0;
		const sampled = started && !active;
		return route.fulfill({ json: {
			active, started, samples: sampled ? 1 : 0,
			storage: { writes: 1, bytes: 1000, skipped: 2, errors: 0 },
			runtime: { heapBytes: 12000, releasedBytes: 1000, goroutines: 16, gc: 3, gcSeconds: 0.01 },
			processes: sampled ? [{ pid: 12345, role: 'client', samples: 1, cpuSamples: 1, meanCpu: 5, peakCpu: 5, meanRss: 50, peakRss: 50 }] : [],
			points: sampled ? [{ at: started + 60, cpu: 5, rss: 50, available: 80 }] : []
		} });
	});
	await page.goto(base + '/settings?tab=system');
	const summary = page.getByText('Сбор данных для разработчиков', { exact: true });
	await expect(summary).toBeVisible();
	expect(requests).toBe(0);
	await summary.press('Enter');
	const card = summary.locator('..');
	await expect(card.getByRole('alert')).toContainText('Ошибка чтения');
	await card.getByText('Обновить', { exact: true }).click();
	await card.getByText('Начать сбор').click();
	await expect(card.getByText(/Первый замер/)).toBeVisible();
	await card.getByText('Остановить сбор').click();
	await expect(card.getByText('Клиент · 12345')).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1)).toBe(true);
	await expect(card.getByRole('link')).toHaveAttribute('href', '/api/system/recording/report');
	await card.locator('summary[aria-label="Действия с отчётом"]').click();
	await card.getByText('Удалить отчёт', { exact: true }).click();
	await page.keyboard.press('Escape');
	await expect(card.getByText('Клиент · 12345')).toBeVisible();
	await card.locator('summary[aria-label="Действия с отчётом"]').click();
	await card.getByText('Удалить отчёт', { exact: true }).click();
	await page.getByRole('button', { name: 'Удалить', exact: true }).click();
	await expect(card.getByText('Начать сбор')).toBeVisible();
}
