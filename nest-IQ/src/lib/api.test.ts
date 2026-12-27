import { ApiError, getHealth, resolveApiUrl } from './api';

const fetchMock = jest.fn();

beforeEach(() => {
  fetchMock.mockReset();
  globalThis.fetch = fetchMock;
});

const reply = (status: number, body: string) =>
  ({ ok: status < 400, status, json: async () => JSON.parse(body) }) as Response;

describe('resolveApiUrl', () => {
  it('prefers the configured URL and drops a trailing slash', () => {
    expect(resolveApiUrl('https://api.example.com/', '192.168.1.5:8081')).toBe('https://api.example.com');
  });
  it('uses the computer running Metro during development', () => {
    expect(resolveApiUrl(undefined, '192.168.1.5:8081')).toBe('http://192.168.1.5:8080');
  });
  it('fails clearly when there is nothing to use', () => {
    expect(() => resolveApiUrl(undefined, undefined)).toThrow('EXPO_PUBLIC_API_URL');
  });
});

describe('getHealth', () => {
  it('returns the health response', async () => {
    fetchMock.mockResolvedValue(reply(200, '{"status":"ok"}'));
    await expect(getHealth()).resolves.toEqual({ status: 'ok' });
    expect(fetchMock.mock.calls[0][0]).toMatch(/\/healthz$/);
  });
  it('keeps the code and message the server sent', async () => {
    fetchMock.mockResolvedValue(reply(503, '{"error":{"code":"not_ready","message":"The service is not ready."}}'));
    await expect(getHealth()).rejects.toMatchObject({ code: 'not_ready', message: 'The service is not ready.', status: 503 });
  });
  it('handles an error page that is not JSON', async () => {
    fetchMock.mockResolvedValue(reply(502, '<html>'));
    await expect(getHealth()).rejects.toMatchObject({ code: 'bad_response', status: 502 });
  });
  it('reports a lost connection', async () => {
    fetchMock.mockRejectedValue(new TypeError('Network request failed'));
    const error = await getHealth().catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ code: 'unreachable' });
  });
});
