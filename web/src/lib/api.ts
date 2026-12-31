import { ApiError, buildReportsQuery, createApiClient } from '@cashcache/core';

export { ApiError, buildReportsQuery, createApiClient };

const client = createApiClient({ baseURL: '' });

export const setAuthHandlers = client.setAuthHandlers;
export const getCachedApi = client.getCachedApi;
export const invalidateApiCache = client.invalidateApiCache;
export const api = client;
