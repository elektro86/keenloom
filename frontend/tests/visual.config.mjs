import { defineConfig } from '@playwright/test';

export default defineConfig({
	testDir: '.',
	testMatch: 'ui.spec.mjs',
	outputDir: '../test-results',
	snapshotPathTemplate: '{testDir}/screenshots/{arg}{ext}',
	updateSnapshots: 'none',
	workers: 3,
	fullyParallel: true,
	timeout: 60000,
	expect: {
		timeout: 4000,
		toHaveScreenshot: { animations: 'disabled', maxDiffPixelRatio: 0.001 }
	},
	use: { locale: 'ru-RU', timezoneId: 'UTC', reducedMotion: 'reduce', serviceWorkers: 'block', actionTimeout: 5000 }
});
