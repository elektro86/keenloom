import type { StorybookConfig } from '@storybook/sveltekit';

export default {
	framework: '@storybook/sveltekit',
	stories: ['./*.stories.ts'],
	async viteFinal(config) {
		// Примеры не должны использовать прокси панели к API роутера.
		if (config.server) delete config.server.proxy;
		return config;
	}
} satisfies StorybookConfig;
