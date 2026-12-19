import { readdirSync, readFileSync } from 'node:fs';
import { basename } from 'node:path';

const read = file => readFileSync(file, 'utf8');
const files = dir => readdirSync(dir, { recursive: true }).map(name => name.replaceAll('\\', '/'));
const catalog = files('.storybook').filter(name => /\.(svelte|stories\.ts)$/.test(name))
	.map(name => read('.storybook/' + name)).join('\n');

// Существующие цвета логотипа и тени. Каждый литерал допускается только один раз.
const legacy = new Map([
	['lib/components/layout/LoginScreen.svelte', new Set(['#29b3ff', '#0077cc', '#ffffff'])],
	['styles/forms.css', new Set(['rgba(0, 0, 0, 0.25)'])],
	['lib/components/InfoTip.svelte', new Set(['rgba(0, 0, 0, 0.52)'])]
]);
const warnings = new Map();
function report(file, message, blocking = true) {
	if (blocking) {
		console.error(file, message);
		process.exitCode = 1;
	} else {
		const group = warnings.get(message) ?? [];
		group.push(file);
		warnings.set(message, group);
	}
}

for (const file of files('src').sort()) {
	if (!/\.(css|svelte)$/.test(file) || file === 'styles/tokens.css') continue;
	const code = read('src/' + file).replace(/\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g, '');
	for (const [value] of code.matchAll(/#[\da-f]{3,8}\b|\b(?:rgba?|hsla?|oklch|oklab|lab|lch)\([^)]*\)/gi)) {
		if (!legacy.get(file)?.delete(value)) report(file, 'Цвет вне tokens.css — ' + value);
	}
	if (!file.endsWith('.svelte')) continue;
	if (/^lib\/components\/(ui|patterns)\//.test(file)) {
		if (/from\s+['"](?:\$lib\/|(?:\.\.\/)+)(?:api|features)\b/.test(code))
			report(file, 'Зависимость общего компонента от API или модуля');
		if (!catalog.includes('/' + basename(file))) report(file, 'Добавьте пример в .storybook');
	}
	if (/<style\b/.test(code)) report(file, 'Локальные стили', false);
	if (/(?:rounded\w*|rounded-\w+|gap|p[xy]?|[wh]|text)-\[\d/.test(code))
		report(file, 'Произвольные размеры', false);
	if (/<dialog\b/.test(code) && !['Modal.svelte', 'ConfirmDialog.svelte'].includes(basename(file)))
		report(file, 'Проверьте возможность использовать Modal', false);
	if (/class="kl-section-head"/.test(code) && basename(file) !== 'FormSection.svelte')
		report(file, 'Проверьте возможность использовать FormSection', false);
}
for (const [message, paths] of warnings) {
	console.warn(message, paths.length, process.argv.includes('--verbose') ? paths.join(', ') : '(подробности с --verbose)');
}
