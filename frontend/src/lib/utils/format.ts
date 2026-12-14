/**
 * Форматирует объём данных в байтах в человекочитаемую строку (Б / КБ / МБ / ГБ).
 */
export function formatBytes(n?: number): string {
	if (!n || n <= 0) return '0 Б';
	if (n < 1024) return `${n} Б`;
	if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} КБ`;
	if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} МБ`;
	return `${(n / (1024 * 1024 * 1024)).toFixed(2)} ГБ`;
}

/**
 * Форматирует размер файла/бинарника в МБ (или '—' при отсутствии значения).
 */
export function formatSizeMB(bytes?: number): string {
	if (!bytes) return '—';
	return `${(bytes / (1024 * 1024)).toFixed(1)} МБ`;
}

/**
 * Форматирует длительность работы (uptime) в секундах в компактный вид (`2д 4ч 15м`).
 */
export function formatUptime(sec: number): string {
	const d = Math.floor(sec / 86400);
	const h = Math.floor((sec % 86400) / 3600);
	const m = Math.floor((sec % 3600) / 60);
	if (d > 0) return `${d}д ${h}ч ${m}м`;
	if (h > 0) return `${h}ч ${m}м`;
	return `${m}м ${sec % 60}с`;
}

/**
 * Убирает CIDR-маску из IP-адреса (`10.100.0.1/24` -> `10.100.0.1`).
 */
export function stripMask(ip?: string): string {
	if (!ip) return '';
	const idx = ip.indexOf('/');
	return idx > 0 ? ip.slice(0, idx) : ip;
}
