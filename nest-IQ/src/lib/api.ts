import Constants from 'expo-constants';
import type { components, operations } from './api-types';

const API_PORT = 8080;
const TIMEOUT_MS = 8000;

type ErrorBody = components['schemas']['Error'];
export type Health = operations['getHealth']['responses'][200]['content']['application/json'];

export class ApiError extends Error {
  constructor(
    /** Stable value to check in code. */
    readonly code: string,
    /** Safe to show to a person. */
    message: string,
    readonly status?: number,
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

async function get<T>(path: string): Promise<T> {
  const url = resolveApiUrl(process.env.EXPO_PUBLIC_API_URL, __DEV__ ? (Constants.expoConfig?.hostUri ?? 'localhost') : undefined);
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), TIMEOUT_MS);

  try {
    let response: Response;
    try {
      response = await fetch(url + path, { signal: controller.signal });
    } catch {
      throw new ApiError('unreachable', "Can't reach the server.");
    }

    let body: unknown;
    try {
      body = await response.json();
    } catch {
      throw new ApiError('bad_response', 'The server sent an unexpected reply.', response.status);
    }

    if (!response.ok) {
      const error = (body as Partial<ErrorBody> | null)?.error;
      throw new ApiError(
        error?.code ?? 'bad_response',
        error?.message ?? 'The server sent an unexpected reply.',
        response.status,
      );
    }
    return body as T;
  } finally {
    clearTimeout(timer);
  }
}

export const getHealth = () => get<Health>('/healthz');
