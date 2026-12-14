export { APIError, request, uploadFormData } from './client';
export * from './types';

import { hubApi } from './hub';
import { systemApi } from './system';
import { vkTurnApi } from './vkturn';

export { hubApi, systemApi, vkTurnApi };

/**
 * Единый фасад API для обратной совместимости импортов (`import { api } from '$lib/api'`).
 * Позволяет обращаться как к `api.*`, так и к доменным клиентам `systemApi` / `vkTurnApi` / `hubApi`.
 */
export const api = {
	...systemApi,
	...vkTurnApi,
	...hubApi
};
