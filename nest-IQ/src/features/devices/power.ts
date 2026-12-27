import { randomUUID } from 'expo-crypto';
import { create } from 'zustand';
import { ApiError } from '@/src/lib/api';
import type { components } from '@/src/lib/api-types';
import { authRequest } from '@/src/lib/session';
import type { Device } from './devices';

type Command = components['schemas']['Command'];
type Result = Pick<Command, 'status' | 'error'>;

const CONFIRM_MS = 5000;

/** What the person asked for and the device has not confirmed yet, by device. */
export const usePendingPower = create<Record<string, boolean>>()(() => ({}));

type Tap = {
  device: Device;
  value: boolean;
  onFail: (message: string) => void;
  sent: boolean;
  commandId?: string;
  timer?: ReturnType<typeof setTimeout>;
  abort: AbortController;
};

const latest = new Map<string, Tap>();
const sending = new Set<string>();
// A result can arrive over the socket before the reply that has the command id.
const results = new Map<string, Result>();

let onSilence: (tap: { deviceId: string; value: boolean; version: number }) => boolean = () => false;
/**
 * Called when nothing was heard for 5 seconds. Return true if the device is
 * known to have changed after all.
 */
export const setOnSilence = (handler: typeof onSilence) => {
  onSilence = handler;
};

/**
 * Shows the new value at once and sends the command. The value is taken back,
 * with a reason, if it fails or is not confirmed in 5 seconds.
 */
export function setPower(device: Device, value: boolean, onFail: (message: string) => void) {
  clearTimeout(latest.get(device.id)?.timer);
  const tap: Tap = { device, value, onFail, sent: false, abort: new AbortController() };
  latest.set(device.id, tap);
  usePendingPower.setState({ [device.id]: value });
  tap.timer = setTimeout(() => {
    tap.abort.abort(); // must not reach the device after we said it failed
    const changed = onSilence({ deviceId: device.id, value, version: device.version });
    finish(tap, changed ? undefined : `${device.name} didn't respond.`);
  }, CONFIRM_MS);
  void send(device.id);
}

/** Sends one at a time, so taps cannot overtake each other. Only the newest matters. */
async function send(deviceId: string) {
  const tap = latest.get(deviceId);
  if (!tap || tap.sent || sending.has(deviceId)) return;
  tap.sent = true;
  sending.add(deviceId);
  try {
    const command = await authRequest<Command>(`/v1/devices/${deviceId}/commands`, {
      method: 'POST',
      headers: { 'Idempotency-Key': randomUUID() },
      body: { capability: 'power', value: tap.value },
      timeoutMs: CONFIRM_MS,
      signal: tap.abort.signal,
    });
    tap.commandId = command.id;
    settle(tap, results.get(command.id) ?? command);
  } catch (error) {
    finish(tap, error instanceof ApiError ? error.message : 'Something went wrong.');
  } finally {
    sending.delete(deviceId);
    void send(deviceId);
  }
}

export function onCommandResult(commandId: string, result: Result) {
  results.set(commandId, result);
  if (results.size > 50) results.delete(results.keys().next().value!);
  for (const tap of latest.values()) {
    if (tap.commandId === commandId) settle(tap, result);
  }
}

function settle(tap: Tap, { status, error }: Result) {
  if (status === 'done') finish(tap);
  if (status === 'failed') finish(tap, reason(tap.device.name, error));
}

function finish(tap: Tap, failure?: string) {
  if (latest.get(tap.device.id) !== tap) return; // a newer tap has taken over
  clearTimeout(tap.timer);
  latest.delete(tap.device.id);
  const { [tap.device.id]: _, ...others } = usePendingPower.getState();
  usePendingPower.setState(others, true);
  if (failure) tap.onFail(failure);
}

function reason(name: string, error: Result['error']) {
  if (error === 'offline') return `${name} is offline.`;
  if (error === 'timeout') return `${name} didn't respond.`;
  return `${name} couldn't be switched. Try again.`;
}

/** Drops everything unconfirmed, for example when signing out. */
export function cancelPower() {
  for (const tap of latest.values()) {
    clearTimeout(tap.timer);
    tap.abort.abort();
  }
  latest.clear();
  results.clear();
  usePendingPower.setState({}, true);
}
