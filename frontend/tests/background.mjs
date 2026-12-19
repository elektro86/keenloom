import { expect } from '@playwright/test';

export async function checkBackground(page, base = 'http://panel.test') {
	const counts = new Map();
	const count = path => counts.get('/api/' + path) ?? 0;
	page.on('request', request => {
		const path = new URL(request.url()).pathname;
		if (path.startsWith('/api/')) counts.set(path, (counts.get(path) ?? 0) + 1);
	});
	await page.addInitScript(() => {
		window.EventSource = class extends EventTarget {
			constructor() { super(); window.eventStream = this; }
			close() {}
		};
		Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' });
	});
	await page.goto(base + '/hub');
	await expect.poll(() => count('modules/hub/status')).toBe(1);
	const before = ['components', 'system/info', 'modules/hub/status'].map(count);
	const burst = () => page.evaluate(() => {
		for (let i = 0; i < 12; i++) {
			for (const type of ['exit.state', 'hub.updated', 'hub.node.changed']) {
				window.eventStream.dispatchEvent(new MessageEvent(type, { data: '{}' }));
			}
		}
	});
	await burst();
	await page.waitForTimeout(1450);
	expect(['components', 'system/info', 'modules/hub/status'].map(count)).toEqual(before);
	expect(count('components/refresh')).toBe(0);
	await page.evaluate(() => {
		Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
		document.dispatchEvent(new Event('visibilitychange'));
	});
	await expect.poll(() => count('components/refresh')).toBe(1);
	await expect.poll(() => count('modules/hub/status')).toBe(2);
	await burst();
	await page.waitForTimeout(500);
	expect(['components', 'system/info', 'modules/hub/status'].map(count)).toEqual(before.map(n => n + 2));

	await page.goto(base + '/settings?tab=components');
	const cores = page.getByRole('button', { name: 'Ядра…', exact: true }).first();
	await expect(cores).toBeVisible();
	await page.evaluate(() => {
		Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
		document.dispatchEvent(new Event('visibilitychange'));
	});
	await cores.press('Enter');
	await expect(page.locator('dialog[open]')).toContainText('Ядра «VK TURN»');
	await page.keyboard.press('Escape');
	await expect(page.locator('dialog[open]')).toHaveCount(0);
}
