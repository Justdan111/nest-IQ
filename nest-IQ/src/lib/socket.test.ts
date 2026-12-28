import { openSocket } from './socket';

class FakeSocket {
  static all: FakeSocket[] = [];
  sent: string[] = [];
  closed = false;
  onopen?: () => void;
  onmessage?: (e: { data: string }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  send(data: string) {
    this.sent.push(data);
  }
  close() {
    this.closed = true;
  }
  ready() {
    this.onopen?.();
    this.onmessage?.({ data: '{"type":"ready"}' });
  }
}

const settle = () => jest.advanceTimersByTimeAsync(0);
const getToken = jest.fn<Promise<string>, [string?]>();
const onEvent = jest.fn();
const onConnected = jest.fn();
let socket: ReturnType<typeof openSocket>;
const sockets = () => FakeSocket.all;

beforeEach(async () => {
  jest.useFakeTimers();
  FakeSocket.all = [];
  globalThis.WebSocket = FakeSocket as never;
  getToken.mockReset().mockResolvedValue('token-1');
  onEvent.mockReset();
  onConnected.mockReset();
  socket = openSocket({ getToken, onEvent, onConnected });
  await settle();
});
afterEach(() => {
  socket.close();
  jest.useRealTimers();
});

it('sends the token as the first message, never in the address', () => {
  sockets()[0].ready();
  expect(sockets()[0].url).toMatch(/^ws:\/\/.*\/v1\/ws$/);
  expect(JSON.parse(sockets()[0].sent[0])).toEqual({ type: 'auth', token: 'token-1' });
  expect(onConnected).toHaveBeenLastCalledWith(true);
});

it('reconnects after a lost connection, waiting longer each time', async () => {
  sockets()[0].onclose?.({ code: 1006 });
  expect(onConnected).toHaveBeenLastCalledWith(false);
  await jest.advanceTimersByTimeAsync(499);
  expect(sockets()).toHaveLength(1);
  await jest.advanceTimersByTimeAsync(501);
  expect(sockets()).toHaveLength(2);
  sockets()[1].onclose?.({ code: 1006 });
  await jest.advanceTimersByTimeAsync(999);
  expect(sockets()).toHaveLength(2);
  await jest.advanceTimersByTimeAsync(1001);
  expect(sockets()).toHaveLength(3);
});

it('gets a new token and reconnects at once when the token expires', async () => {
  sockets()[0].ready();
  sockets()[0].onclose?.({ code: 4401 });
  await settle();
  expect(getToken).toHaveBeenLastCalledWith('token-1');
  expect(sockets()).toHaveLength(2);
});

// Some hosting proxies drop the close code, so the server also says it in a message.
it('acts on the closing message without waiting for the connection to end', async () => {
  sockets()[0].ready();
  onEvent.mockClear();
  sockets()[0].onmessage?.({ data: '{"type":"closing","code":4401}' });
  await settle();
  expect(sockets()[0].closed).toBe(true);
  expect(getToken).toHaveBeenLastCalledWith('token-1');
  expect(sockets()).toHaveLength(2);
  expect(onEvent).not.toHaveBeenCalled();
  sockets()[0].onclose?.({ code: 1006 }); // the real end, 20 seconds later
  await jest.advanceTimersByTimeAsync(5000);
  expect(sockets()).toHaveLength(2);
});

it('waits before returning to a server that is restarting', async () => {
  sockets()[0].ready();
  sockets()[0].onmessage?.({ data: '{"type":"closing","code":1001}' });
  await settle();
  expect(onConnected).toHaveBeenLastCalledWith(false);
  expect(sockets()).toHaveLength(1);
  await jest.advanceTimersByTimeAsync(1000);
  expect(sockets()).toHaveLength(2);
});

it('does not hammer a server that refuses every token', async () => {
  sockets()[0].onclose?.({ code: 4401 });
  await settle();
  expect(sockets()).toHaveLength(1);
});

it('gives up on a connection that never becomes ready', async () => {
  sockets()[0].onopen?.();
  await jest.advanceTimersByTimeAsync(11_000);
  expect(sockets()[0].closed).toBe(true);
  expect(sockets()).toHaveLength(2);
});

it('keeps trying while the token cannot be refreshed', async () => {
  sockets()[0].ready();
  getToken.mockRejectedValueOnce(new Error('offline'));
  sockets()[0].onclose?.({ code: 1006 });
  await jest.advanceTimersByTimeAsync(5000);
  expect(sockets()).toHaveLength(2);
});

it('ignores an old connection after reconnecting', async () => {
  sockets()[0].ready();
  socket.reconnect();
  await settle();
  sockets()[1].ready();
  onEvent.mockClear();
  onConnected.mockClear();
  sockets()[0].onmessage?.({ data: '{"type":"device.state"}' });
  sockets()[0].onclose?.({ code: 1006 });
  expect(onEvent).not.toHaveBeenCalled();
  expect(onConnected).not.toHaveBeenCalled();
});

it('stays closed once stopped, even while waiting for a token', async () => {
  let give!: (t: string) => void;
  getToken.mockReturnValueOnce(new Promise((r) => (give = r)));
  socket.reconnect();
  socket.close();
  give('late');
  await jest.advanceTimersByTimeAsync(60_000);
  expect(sockets()).toHaveLength(1);
});

it('survives a message it cannot read', () => {
  sockets()[0].ready();
  expect(() => sockets()[0].onmessage?.({ data: '<html>' })).not.toThrow();
});
