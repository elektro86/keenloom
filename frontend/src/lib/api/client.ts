/**
 * Ошибка HTTP API keenloom с кодом статуса, машиночитаемым кодом и опциональным Retry-After (для rate-limit входа).
 */
export class APIError extends Error {
	status: number;
	code: string;
	retryAfter?: number;

	constructor(status: number, message: string, code = 'ERROR', retryAfter?: number) {
		super(message);
		this.name = 'APIError';
		this.status = status;
		this.code = code;
		this.retryAfter = retryAfter;
	}
}

/**
 * Базовый типизированный JSON-запрос к backend API.
 * Всегда передаёт cookies сессии (`same-origin`) и заголовок `X-Requested-With: keenloom` (CSRF-защита).
 */
export async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(path, {
		credentials: 'same-origin',
		headers: {
			'Content-Type': 'application/json',
			'X-Requested-With': 'keenloom',
			...(init?.headers ?? {})
		},
		...init
	});
	const body: Record<string, unknown> = await res.json().catch(() => ({}));
	if (!res.ok) {
		throw new APIError(
			res.status,
			typeof body.error === 'string' ? body.error : `HTTP ${res.status}`,
			typeof body.code === 'string' ? body.code : 'ERROR',
			typeof body.retryAfter === 'number' ? body.retryAfter : undefined
		);
	}
	return body as T;
}

/**
 * Загрузка бинарного файла (multipart/form-data) на backend API без ручной установки Content-Type.
 */
export async function uploadFormData<T>(path: string, formData: FormData): Promise<T> {
	const res = await fetch(path, {
		method: 'POST',
		credentials: 'same-origin',
		headers: {
			'X-Requested-With': 'keenloom'
		},
		body: formData
	});
	const body: Record<string, unknown> = await res.json().catch(() => ({}));
	if (!res.ok) {
		throw new APIError(
			res.status,
			typeof body.error === 'string' ? body.error : `HTTP ${res.status}`,
			typeof body.code === 'string' ? body.code : 'ERROR'
		);
	}
	return body as T;
}
