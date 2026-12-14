import { APIError } from '$lib/api';

/**
 * Извлекает человекочитаемое сообщение из ошибки API или произвольного исключения.
 */
export function getErrorMessage(err: unknown, fallback = 'Неизвестная ошибка'): string {
	if (err instanceof APIError) return err.message;
	if (err instanceof Error && err.message) return err.message;
	return fallback;
}
