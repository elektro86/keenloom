import type { Preview } from '@storybook/sveltekit';
import '../src/app.css';

export default {
	globalTypes: {
		theme: {
			toolbar: {
				icon: 'paintbrush',
				items: [
					{ value: 'light', title: 'Светлая' },
					{ value: 'dark', title: 'Тёмная' }
				],
				dynamicTitle: true
			}
		}
	},
	initialGlobals: { theme: 'light' },
	decorators: [
		(story, { globals }) => {
			// Storybook загружает собственный HTML вместо src/app.html.
			document.documentElement.lang = 'ru';
			document.documentElement.classList.toggle('no-native-switch', !('switch' in HTMLInputElement.prototype));
			document.documentElement.style.colorScheme = globals.theme;
			document.body.style.background = 'var(--bg)';
			return story();
		}
	]
} satisfies Preview;
