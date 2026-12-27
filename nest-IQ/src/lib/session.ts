import { File, Paths } from 'expo-file-system';
import * as SecureStore from 'expo-secure-store';
import { create } from 'zustand';
import { ApiError, request, type RequestOptions } from './api';
import type { components } from './api-types';

type Session = components['schemas']['Session'];
export type SessionUser = components['schemas']['User'];
type Saved = { refreshToken: string; user: SessionUser };

type SessionState = {
  status: 'loading' | 'signedOut' | 'signedIn';
  user: SessionUser | null;
  /** Why the last sign-in ended, if one did while the app was open. */
  ended: 'signedOut' | 'expired' | null;
};

const KEY = 'session';
const EARLY_MS = 30_000; // refresh slightly before the access token expires

export const useSession = create<SessionState>()(() => ({ status: 'loading', user: null, ended: null }));

// Tokens stay out of the store, so no component or log can pick them up. The
// access token is never written to disk.
let current: Saved | null = null;
let access: { token: string; expiresAt: number } | null = null;
let refreshing: Promise<string> | null = null;

// One write at a time, so a slow save cannot land after a sign-out's delete.
let writing: Promise<unknown> = Promise.resolve();
function write(saved: Saved | null): Promise<unknown> {
  writing = writing
    .then(() =>
      saved
        ? SecureStore.setItemAsync(KEY, JSON.stringify(saved), {
            keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
          })
        : SecureStore.deleteItemAsync(KEY),
    )
    .catch(() => {}); // the worst case is signing in again next time
  return writing;
}

async function accept(session: Session): Promise<void> {
  current = { refreshToken: session.refresh_token, user: session.user };
  access = { token: session.access_token, expiresAt: Date.now() + session.expires_in * 1000 - EARLY_MS };
  await write(current);
}

function end(reason: 'signedOut' | 'expired') {
  current = null;
  access = null;
  refreshing = null;
  void write(null);
  useSession.setState({ status: 'signedOut', user: null, ended: reason });
}

/** Called once when the app starts. Works without a connection. */
export async function restoreSession(): Promise<void> {
  try {
    // iOS keeps the keychain when an app is deleted. This file is deleted with
    // the app, so if it is missing the saved session is from an old install.
    const installed = new File(Paths.document, 'installed');
    if (!installed.exists) {
      await SecureStore.deleteItemAsync(KEY);
      installed.create();
    }
    const saved = await SecureStore.getItemAsync(KEY);
    current = saved ? (JSON.parse(saved) as Saved) : null;
  } catch {
    current = null;
  }
  useSession.setState(
    current ? { status: 'signedIn', user: current.user } : { status: 'signedOut', user: null },
  );
}

function enter() {
  if (current) useSession.setState({ status: 'signedIn', user: current.user, ended: null });
}

export async function signIn(email: string, password: string): Promise<void> {
  await accept(await request<Session>('/v1/auth/login', { method: 'POST', body: { email, password } }));
  enter();
}

/**
 * Creates the account and saves the session. Call the returned function to open
 * the app, so the screen can show its success message first.
 */
export async function signUp(name: string, email: string, password: string): Promise<() => void> {
  await accept(await request<Session>('/v1/auth/register', { method: 'POST', body: { name, email, password } }));
  return enter;
}

export async function signOut(): Promise<void> {
  const refreshToken = current?.refreshToken;
  end('signedOut'); // first, so it works without a connection
  if (refreshToken) {
    await request('/v1/auth/logout', { method: 'POST', body: { refresh_token: refreshToken } }).catch(() => {});
  }
}

/**
 * Returns a usable access token. Pass a token the server refused to get a
 * different one. Simultaneous callers share one refresh, because a refresh
 * token works only once.
 */
export async function getAccessToken(refused?: string): Promise<string> {
  if (!current) throw signedOutError();
  if (access && access.token !== refused && Date.now() < access.expiresAt) return access.token;
  if (!refreshing) {
    const mine = refresh();
    const clear = () => {
      if (refreshing === mine) refreshing = null;
    };
    refreshing = mine;
    mine.then(clear, clear);
  }
  return refreshing;
}

async function refresh(): Promise<string> {
  const before = current!;
  let session: Session;
  try {
    session = await request<Session>('/v1/auth/refresh', {
      method: 'POST',
      body: { refresh_token: before.refreshToken },
    });
  } catch (error) {
    // Only a clear "no" ends the session. A lost connection does not.
    if (current === before && error instanceof ApiError && error.status === 401) end('expired');
    throw error;
  }
  // Signed out meanwhile: the server has revoked this session too.
  if (current !== before) throw signedOutError();
  await accept(session);
  return session.access_token;
}

/** A request as the signed-in user. Refreshes the session once if needed. */
export async function authRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const token = await getAccessToken();
  try {
    return await request<T>(path, { ...options, token });
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 401) throw error;
    return request<T>(path, { ...options, token: await getAccessToken(token) });
  }
}

const signedOutError = () => new ApiError('signed_out', 'Please sign in again.', 401);
