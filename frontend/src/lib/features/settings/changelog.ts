export type MdToken = {
	kind: 'text' | 'bold' | 'code' | 'link';
	text: string;
	href?: string;
};

export interface ChangelogGroup {
	title: string;
	paragraphs: MdToken[][];
	items: MdToken[][];
}

export interface ChangelogSection {
	heading: string;
	paragraphs: MdToken[][];
	groups: ChangelogGroup[];
	items: MdToken[][];
}

/**
 * Разбирает inline-разметку Markdown (`**bold**`, `` `code` ``, `[text](https://...)`) в массив токенов.
 */
export function tokenizeMdInline(input: string): MdToken[] {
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

/**
 * Парсит `CHANGELOG.md` в структурированные секции с заранее токенизированными строками,
 * чтобы шаблон не выполнял повторный regex-парсинг при каждом ре-рендере.
 */
export function parseChangelog(markdown: string): ChangelogSection[] {
	if (!markdown) return [];
	const sections: ChangelogSection[] = [];
	let curSec: ChangelogSection | null = null;
	let curGroup: ChangelogGroup | null = null;

	for (const rawLine of markdown.split(/\r?\n/)) {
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
			const tokens = tokenizeMdInline(line.slice(2).trim());
			if (curGroup) curGroup.items.push(tokens);
			else curSec.items.push(tokens);
		} else if (curSec && !line.startsWith('#')) {
			const tokens = tokenizeMdInline(line);
			if (curGroup) curGroup.paragraphs.push(tokens);
			else curSec.paragraphs.push(tokens);
		}
	}

	// Убираем пустые секции (например, пустой [Unreleased] на стабильной ветке main)
	return sections
		.map((s) => ({
			...s,
			groups: s.groups.filter((g) => g.items.length > 0 || g.paragraphs.length > 0)
		}))
		.filter((s) => s.items.length > 0 || s.paragraphs.length > 0 || s.groups.length > 0);
}

type Semver = [number, number, number];

export function isUnreleasedHeading(heading: string): boolean {
	return /^\[?unreleased\]?/i.test(heading.trim());
}

/** Заголовок секции для UI: `[Unreleased]` — это изменения dev-ветки, ещё не вошедшие в релиз. */
export function displayHeading(heading: string): string {
	return isUnreleasedHeading(heading) ? 'В разработке (dev)' : heading;
}

/** Достаёт `X.Y.Z` из строки вида `[0.2.4] — 2026-12-15`, `0.2.4-dev.3` или `v0.2.4`; иначе `null`. */
export function parseSemver(input: string): Semver | null {
	const m = /^\s*\[?v?(\d+)\.(\d+)\.(\d+)/.exec(input);
	return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
}

function cmpSemver(a: Semver, b: Semver): number {
	for (let i = 0; i < 3; i++) {
		if (a[i] !== b[i]) return a[i] - b[i];
	}
	return 0;
}

/**
 * Оставляет только актуальные для пользователя секции:
 * - есть обновление: версии `current < v <= latest` (+ `[Unreleased]` для dev-ветки);
 * - обновления нет: только секция установленной версии (самая свежая `v <= current`).
 * Если версии не удалось разобрать или фильтр ничего не оставил — возвращает все секции.
 */
export function filterChangelogForUser(
	sections: ChangelogSection[],
	currentVersion: string,
	latestVersion: string,
	updateAvailable: boolean
): ChangelogSection[] {
	const current = parseSemver(currentVersion);
	if (!current) return sections;
	const latest = parseSemver(latestVersion) ?? current;

	const versioned = sections
		.map((s) => ({ s, v: parseSemver(s.heading) }))
		.filter((x): x is { s: ChangelogSection; v: Semver } => x.v !== null);

	let picked: ChangelogSection[];
	if (updateAvailable) {
		picked = sections.filter((s) => {
			if (isUnreleasedHeading(s.heading)) return true;
			const v = parseSemver(s.heading);
			return v !== null && cmpSemver(v, current) > 0 && cmpSemver(v, latest) <= 0;
		});
	} else if (/-/.test(currentVersion) && sections.some((s) => isUnreleasedHeading(s.heading))) {
		// dev-сборка: изменения ещё не вошли в релиз и лежат в [Unreleased].
		picked = sections.filter((s) => isUnreleasedHeading(s.heading));
	} else {
		const installed = versioned.filter((x) => cmpSemver(x.v, current) <= 0).sort((a, b) => cmpSemver(b.v, a.v))[0];
		picked = installed ? [installed.s] : [];
	}
	return picked.length > 0 ? picked : sections;
}
