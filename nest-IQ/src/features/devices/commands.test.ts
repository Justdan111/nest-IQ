import { ApiError } from '@/src/lib/api';
import { authRequest } from '@/src/lib/session';
import type { Device } from './devices';
import { cancelChanges, change, onCommandResult, setOnSilence, pendingValue } from './commands';

let mockKeys = 0;
jest.mock('expo-crypto', () => ({ randomUUID: () => `key-${++mockKeys}` }));
jest.mock('@/src/lib/session', () => ({ authRequest: jest.fn() }));
const send = jest.mocked(authRequest);

const lamp: Device = {
  id: 'd1', home_id: 'h1', type: 'light', name: 'Lamp', capabilities: ['power', 'brightness'], options: {},
  state: { power: false }, online: true, version: 1,
};
const accepted = (id: string) => ({ id, device_id: 'd1', status: 'pending' });
const shown = () => pendingValue('d1', 'power');
const settle = () => jest.advanceTimersByTimeAsync(0);
const sentValues = () => send.mock.calls.map(([, o]) => (o!.body as { value: boolean }).value);
const onFail = jest.fn();

beforeEach(() => {
  jest.useFakeTimers();
  send.mockReset();
  onFail.mockReset();
  setOnSilence(() => false);
});
afterEach(() => {
  cancelChanges();
  jest.useRealTimers();
});

it('shows the change at once and settles when it is confirmed', async () => {
  send.mockResolvedValue(accepted('c1'));
  change(lamp, 'power', true, onFail);
  expect(shown()).toBe(true);
  await settle();
  expect(shown()).toBe(true);
  onCommandResult('c1', { status: 'done' });
  expect(shown()).toBeUndefined();
  await jest.advanceTimersByTimeAsync(10_000);
  expect(onFail).not.toHaveBeenCalled();
});

it.each([
  ['offline', 'Lamp is offline.'],
  ['timeout', "Lamp didn't respond."],
  ['interrupted', "Lamp couldn't be changed. Try again."],
] as const)('rolls back when the result is %s', async (error, message) => {
  send.mockResolvedValue(accepted('c1'));
  change(lamp, 'power', true, onFail);
  await settle();
  onCommandResult('c1', { status: 'failed', error });
  expect(shown()).toBeUndefined();
  expect(onFail).toHaveBeenCalledWith(message);
});

it('rolls back when the server cannot be reached', async () => {
  send.mockRejectedValue(new ApiError('unreachable', "Can't reach the server."));
  change(lamp, 'power', true, onFail);
  await settle();
  expect(shown()).toBeUndefined();
  expect(onFail).toHaveBeenCalledWith("Can't reach the server.");
});

it('rolls back after 5 seconds without an answer', async () => {
  send.mockResolvedValue(accepted('c1'));
  change(lamp, 'power', true, onFail);
  await jest.advanceTimersByTimeAsync(4999);
  expect(shown()).toBe(true);
  await jest.advanceTimersByTimeAsync(1);
  expect(shown()).toBeUndefined();
  expect(onFail).toHaveBeenCalledWith("Lamp didn't respond.");
  onCommandResult('c1', { status: 'failed', error: 'timeout' }); // the server's own timeout, just after
  expect(onFail).toHaveBeenCalledTimes(1);
});

it('does not report a failure if only the result was missed', async () => {
  send.mockResolvedValue(accepted('c1'));
  setOnSilence(({ deviceId, value, version }) => deviceId === 'd1' && value === true && version === 1);
  change(lamp, 'power', true, onFail);
  await jest.advanceTimersByTimeAsync(5000);
  expect(shown()).toBeUndefined();
  expect(onFail).not.toHaveBeenCalled();
});

it('accepts a result that arrives before the reply', async () => {
  let reply!: (v: unknown) => void;
  send.mockReturnValue(new Promise((r) => (reply = r)));
  change(lamp, 'power', true, onFail);
  onCommandResult('c1', { status: 'done' });
  reply(accepted('c1'));
  await settle();
  expect(shown()).toBeUndefined();
});

it('sends quick taps one at a time and ends on the last', async () => {
  const replies: ((v: unknown) => void)[] = [];
  send.mockImplementation(() => new Promise((r) => replies.push(r)));
  for (const value of [true, false, true, false]) change(lamp, 'power', value, onFail);
  expect(sentValues()).toEqual([true]);
  replies[0](accepted('c1'));
  await settle();
  expect(sentValues()).toEqual([true, false]); // the two in between never mattered
  onCommandResult('c1', { status: 'done' }); // the old one must not end the wait
  expect(shown()).toBe(false);
  replies[1](accepted('c2'));
  await settle();
  onCommandResult('c2', { status: 'done' });
  expect(shown()).toBeUndefined();
});

it('keeps two controls of one device apart', async () => {
  send.mockResolvedValueOnce(accepted('c1')).mockResolvedValueOnce(accepted('c2'));
  change(lamp, 'power', true, onFail);
  change(lamp, 'brightness', 40, onFail);
  await settle();
  expect(send.mock.calls.map(([, o]) => o!.body)).toEqual([
    { capability: 'power', value: true },
    { capability: 'brightness', value: 40 },
  ]);
  onCommandResult('c1', { status: 'done' });
  expect(shown()).toBeUndefined();
  expect(pendingValue('d1', 'brightness')).toBe(40);
  onCommandResult('c2', { status: 'failed', error: 'timeout' });
  expect(pendingValue('d1', 'brightness')).toBeUndefined();
  expect(onFail).toHaveBeenCalledTimes(1);
});

it('uses a new key for each tap', async () => {
  send.mockResolvedValue(accepted('c1'));
  change(lamp, 'power', true, onFail);
  await settle();
  change(lamp, 'power', false, onFail);
  await settle();
  const keys = send.mock.calls.map(([, o]) => o!.headers!['Idempotency-Key']);
  expect(new Set(keys).size).toBe(2);
});

it('never sends a waiting tap after it was reported as failed', async () => {
  let reply!: (v: unknown) => void;
  send.mockReturnValueOnce(new Promise((r) => (reply = r)));
  change(lamp, 'power', true, onFail);
  change(lamp, 'power', false, onFail);
  await jest.advanceTimersByTimeAsync(5000);
  expect(onFail).toHaveBeenCalledTimes(1);
  reply(accepted('c1'));
  await settle();
  expect(send).toHaveBeenCalledTimes(1);
});

it('gives up on the request itself after 5 seconds', async () => {
  send.mockReturnValue(new Promise(() => {}));
  change(lamp, 'power', true, onFail);
  const signal = send.mock.calls[0][1]!.signal!;
  expect(signal.aborted).toBe(false);
  await jest.advanceTimersByTimeAsync(5000);
  expect(signal.aborted).toBe(true);
});
