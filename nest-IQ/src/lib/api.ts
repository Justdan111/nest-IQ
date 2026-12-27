import Constants from 'expo-constants';
import type { components, operations } from './api-types';

const API_PORT = 8080;
// Long, because the free host puts the API to sleep and takes about a minute to
// wake it. Giving up on a token refresh that the server still completes would
// sign the person out.
const TIMEOUT_MS = 90_000;

type ErrorBody = components['schemas']['Error'];
export type Health = operations['getHealth']['responses'][200]['content']['application/json'];

export class ApiError extends Error {
  constructor(
    /** Stable value to check in code. */
    readonly code: string,
    /** Safe to show to a person. */
    message: string,
    readonly status?: number,
    /** The input that was wrong, if the server named one. */
    readonly field?: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

/**
 * During development the API runs on the same computer as Metro, so a phone on
 * the same Wi-Fi finds it without any setup. Builds for testers must set
 * EXPO_PUBLIC_API_URL.
 */
export function resolveApiUrl(configured?: string, metroHost?: string): string {
  if (configured) return configured.replace(/\/+$/, '');
  const host = metroHost?.split(':')[0];
  if (host) return `http://${host}:${API_PORT}`;
  throw new Error('Set EXPO_PUBLIC_API_URL to the address of the NestIQ API.');
}

export const apiUrl = () =>
  resolveApiUrl(process.env.EXPO_PUBLIC_API_URL, __DEV__ ? (Constants.expoConfig?.hostUri ?? 'localhost') : undefined);

export type RequestOptions = {
  method?: 'GET' | 'POST';
  body?: object;
  headers?: Record<string, string>;
  token?: string;
  timeoutMs?: number;
  /** Lets the caller give up early. */
  signal?: AbortSignal;
};

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, headers, token, timeoutMs = TIMEOUT_MS, signal } = options;
  const url = apiUrl() + path;
  // Never send something the caller has already given up on.
  if (signal?.aborted) throw new ApiError('unreachable', "Can't reach the server.");
  const controller = new AbortController();
  const abort = () => controller.abort();
  const timer = setTimeout(abort, timeoutMs);
  signal?.addEventListener('abort', abort);

  try {
    let response: Response;
    try {
      response = await fetch(url, {
        method,
        signal: controller.signal,
        headers: {
          ...(body && { 'Content-Type': 'application/json' }),
          ...(token && { Authorization: `Bearer ${token}` }),
          ...headers,
        },
        body: body && JSON.stringify(body),
      });
    } catch {
      throw new ApiError('unreachable', "Can't reach the server.");
    }
    if (response.status === 204) return undefined as T;

    let reply: unknown;
    try {
      reply = await response.json();
    } catch {
      throw new ApiError('bad_response', 'The server sent an unexpected reply.', response.status);
    }

    if (!response.ok) {
      const error = (reply as Partial<ErrorBody> | null)?.error;
      throw new ApiError(
        error?.code ?? 'bad_response',
        error?.message ?? 'The server sent an unexpected reply.',
        response.status,
        error?.field,
      );
    }
    return reply as T;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}

export const getHealth = () => request<Health>('/healthz');
