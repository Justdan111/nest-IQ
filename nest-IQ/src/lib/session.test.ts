import * as SecureStore from 'expo-secure-store';

const mockFiles = new Set<string>();
const mockKeychain = new Map<string, string>();
jest.mock('expo-file-system', () => ({
  Paths: { document: 'doc' },
  File: class {
    path: string;
    constructor(...parts: string[]) {
      this.path = parts.join('/');
    }
    get exists() {
      return mockFiles.has(this.path);
    }
    create() {
      mockFiles.add(this.path);
    }
  },
}));
jest.mock('expo-secure-store', () => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1,
  getItemAsync: jest.fn(async (k: string) => mockKeychain.get(k) ?? null),
  setItemAsync: jest.fn(async (k: string, v: string) => void mockKeychain.set(k, v)),
  deleteItemAsync: jest.fn(async (k: string) => void mockKeychain.delete(k)),
}));

const user = { id: 'u1', name: 'Dan', email: 'dan@example.com' };
const sessionBody = (n: number, expires_in = 900) => ({ user, access_token: `access-${n}`, refresh_token: `refresh-${n}`, expires_in });
const reply = (status: number, body?: unknown) => ({ ok: status < 400, status, json: async () => body }) as Response;
const refused = (code = 'unauthorized') => reply(401, { error: { code, message: 'No.' } });

type Call = { path: string; token?: string; body?: Record<string, string> };
let calls: Call[];
let answer: (call: Call) => Response | Promise<Response>;

// A fresh copy of the module each time is the same as restarting the app.
function startApp() {
  jest.resetModules();
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  return require('./session') as typeof import('./session');
}

beforeEach(() => {
  mockFiles.clear();
  mockKeychain.clear();
  calls = [];
  globalThis.fetch = jest.fn(async (url: string, init: RequestInit) => {
    const headers = init.headers as Record<string, string>;
    const call = {
      path: url.replace(/^.*?(\/v1)/, '$1'),
      token: headers.Authorization?.replace('Bearer ', ''),
      body: init.body ? JSON.parse(init.body as string) : undefined,
    };
    calls.push(call);
    return answer(call);
  }) as never;
});

async function signedIn(expiresIn = 900) {
  const app = startApp();
  await app.restoreSession();
  answer = () => reply(200, sessionBody(1, expiresIn));
  await app.signIn('dan@example.com', 'correct horse');
  calls = [];
  return app;
}

it('stays signed in after a restart, even without a connection', async () => {
  await signedIn();
  answer = () => Promise.reject(new TypeError('offline'));
  const app = startApp();
  await app.restoreSession();
  expect(app.useSession.getState()).toMatchObject({ status: 'signedIn', user });
  await expect(app.authRequest('/v1/x')).rejects.toMatchObject({ code: 'unreachable' });
  expect(app.useSession.getState().status).toBe('signedIn');
});

it('never saves the access token', async () => {
  await signedIn();
  expect([...mockKeychain.values()].join()).toContain('refresh-1');
  expect([...mockKeychain.values()].join()).not.toContain('access-1');
});

it('ignores a session left behind by a deleted app', async () => {
  await signedIn();
  mockFiles.clear(); // deleting the app removes its files, not its keychain
  const app = startApp();
  await app.restoreSession();
  expect(app.useSession.getState().status).toBe('signedOut');
  expect(mockKeychain.size).toBe(0);
});

it('starts signed out when the saved session cannot be read', async () => {
  await signedIn();
  mockKeychain.set('session', '{broken');
  const app = startApp();
  await app.restoreSession();
  expect(app.useSession.getState().status).toBe('signedOut');
});

it('shares one refresh between requests that fail together', async () => {
  const app = await signedIn();
  answer = async (c) => {
    if (c.path === '/v1/auth/refresh') return reply(200, sessionBody(2));
    return c.token === 'access-2' ? reply(200, { ok: true }) : refused();
  };
  const results = await Promise.all(['/v1/a', '/v1/b', '/v1/c'].map((p) => app.authRequest(p)));
  expect(results).toEqual([{ ok: true }, { ok: true }, { ok: true }]);
  expect(calls.filter((c) => c.path === '/v1/auth/refresh')).toHaveLength(1);
  expect(mockKeychain.get('session')).toContain('refresh-2');
});

it('refreshes before the access token expires', async () => {
  const app = await signedIn(20); // under the 30 second margin
  answer = (c) => (c.path === '/v1/auth/refresh' ? reply(200, sessionBody(2)) : reply(200, {}));
  await app.authRequest('/v1/a');
  expect(calls.map((c) => c.path)).toEqual(['/v1/auth/refresh', '/v1/a']);
});

it('ends the session when the server refuses the refresh token', async () => {
  const app = await signedIn();
  answer = () => refused();
  await expect(app.authRequest('/v1/a')).rejects.toMatchObject({ status: 401 });
  expect(app.useSession.getState()).toEqual({ status: 'signedOut', user: null, ended: 'expired' });
  await Promise.resolve();
  expect(mockKeychain.size).toBe(0);
});

it('does not ask twice when a new token is refused as well', async () => {
  const app = await signedIn();
  answer = (c) => (c.path === '/v1/auth/refresh' ? reply(200, sessionBody(2)) : refused());
  await expect(app.authRequest('/v1/a')).rejects.toMatchObject({ status: 401 });
  expect(calls).toHaveLength(3);
});

it('signs out without a connection', async () => {
  const app = await signedIn();
  answer = () => Promise.reject(new TypeError('offline'));
  await app.signOut();
  expect(app.useSession.getState().status).toBe('signedOut');
  expect(mockKeychain.size).toBe(0);
  await expect(app.authRequest('/v1/a')).rejects.toMatchObject({ code: 'signed_out' });
});

it('stays signed out when a refresh finishes after signing out', async () => {
  const app = await signedIn(20);
  let finish!: (r: Response) => void;
  answer = (c) => (c.path === '/v1/auth/refresh' ? new Promise((r) => (finish = r)) : reply(204));
  const pending = app.authRequest('/v1/a').catch((e) => e);
  await Promise.resolve();
  await app.signOut();
  finish(reply(200, sessionBody(2)));
  expect(await pending).toMatchObject({ code: 'signed_out' });
  expect(app.useSession.getState().status).toBe('signedOut');
  expect(mockKeychain.size).toBe(0);
});

it('does not mix up two accounts when switching quickly', async () => {
  const app = await signedIn(20);
  let finish!: (r: Response) => void;
  answer = (c) => (c.path === '/v1/auth/refresh' ? new Promise((r) => (finish = r)) : reply(204));
  const old = app.authRequest('/v1/a').catch((e) => e);
  await Promise.resolve();
  await app.signOut();
  answer = () => reply(200, sessionBody(7));
  await app.signIn('other@example.com', 'correct horse');
  finish(reply(200, sessionBody(2)));
  expect(await old).toMatchObject({ code: 'signed_out' });
  await expect(app.getAccessToken()).resolves.toBe('access-7');
  expect(mockKeychain.get('session')).toContain('refresh-7');
});

it('opens the app after sign-up only when told to', async () => {
  const app = startApp();
  await app.restoreSession();
  answer = () => reply(201, sessionBody(1));
  const enter = await app.signUp('Dan', 'dan@example.com', 'correct horse');
  expect(app.useSession.getState().status).toBe('signedOut');
  expect(mockKeychain.get('session')).toContain('refresh-1');
  enter();
  expect(app.useSession.getState()).toMatchObject({ status: 'signedIn', user });
});

it('keeps the session on this device only', async () => {
  await signedIn();
  const { setItemAsync } = jest.requireMock('expo-secure-store') as typeof SecureStore;
  expect(jest.mocked(setItemAsync).mock.calls.at(-1)?.[2]).toEqual({ keychainAccessible: 1 });
});
