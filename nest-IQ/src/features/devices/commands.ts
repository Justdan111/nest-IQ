import { randomUUID } from 'expo-crypto';
import { create } from 'zustand';
import { ApiError } from '@/src/lib/api';
import type { components } from '@/src/lib/api-types';
import { authRequest } from '@/src/lib/session';
import type { Device } from './devices';

type Command = components['schemas']['Command'];
type Result = Pick<Command, 'status' | 'error'>;

const CONFIRM_MS = 5000;

export type Capability = 'power' | 'brightness' | 'target_temp' | 'mode';
type Value<C extends Capability = Capability> = NonNullable<Device['state'][C]>;

const keyOf = (deviceId: string, capability: Capability) => `${deviceId} ${capability}`;

/** What the person asked for and the device has not confirmed yet. */
const usePending = create<Record<string, Value>>()(() => ({}));

export const pendingValue = (deviceId: string, capability: Capability) =>
  usePending.getState()[keyOf(deviceId, capability)];

/** The value being waited for, or undefined when there is none. */
export const usePendingValue = <C extends Capability>(deviceId: string, capability: C) =>
  usePending((s) => s[keyOf(deviceId, capability)] as Value<C> | undefined);

/** One change someone asked for. */
type Tap = {
  key: string;
  device: Device;
  capability: Capability;
  value: Value;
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

let onSilence: (tap: { deviceId: string; capability: Capability; value: Value; version: number }) => boolean = () => false;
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
export function change<C extends Capability>(
  device: Device,
  capability: C,
  value: Value<C>,
  onFail: (message: string) => void,
) {
  const key = keyOf(device.id, capability);
  clearTimeout(latest.get(key)?.timer);
  const tap: Tap = { key, device, capability, value, onFail, sent: false, abort: new AbortController() };
  latest.set(key, tap);
  usePending.setState({ [key]: value });
  tap.timer = setTimeout(() => {
    tap.abort.abort(); // must not reach the device after we said it failed
    const changed = onSilence({ deviceId: device.id, capability, value, version: device.version });
    finish(tap, changed ? undefined : `${device.name} didn't respond.`);
  }, CONFIRM_MS);
  void send(key);
}

/** Sends one at a time, so taps cannot overtake each other. Only the newest matters. */
async function send(key: string) {
  const tap = latest.get(key);
  if (!tap || tap.sent || sending.has(key)) return;
  tap.sent = true;
  sending.add(key);
  try {
    const command = await authRequest<Command>(`/v1/devices/${tap.device.id}/commands`, {
      method: 'POST',
      headers: { 'Idempotency-Key': randomUUID() },
      body: { capability: tap.capability, value: tap.value },
      timeoutMs: CONFIRM_MS,
      signal: tap.abort.signal,
    });
    tap.commandId = command.id;
    settle(tap, results.get(command.id) ?? command);
  } catch (error) {
    finish(tap, error instanceof ApiError ? error.message : 'Something went wrong.');
  } finally {
    sending.delete(key);
    void send(key);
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
  if (latest.get(tap.key) !== tap) return; // a newer tap has taken over
  clearTimeout(tap.timer);
  latest.delete(tap.key);
  const { [tap.key]: _, ...others } = usePending.getState();
  usePending.setState(others, true);
  if (failure) tap.onFail(failure);
}

function reason(name: string, error: Result['error']) {
  if (error === 'offline') return `${name} is offline.`;
  if (error === 'timeout') return `${name} didn't respond.`;
  return `${name} couldn't be changed. Try again.`;
}

/** Drops everything unconfirmed, for example when signing out. */
export function cancelChanges() {
  for (const tap of latest.values()) {
    clearTimeout(tap.timer);
    tap.abort.abort();
  }
  latest.clear();
  results.clear();
  usePending.setState({}, true);
}
