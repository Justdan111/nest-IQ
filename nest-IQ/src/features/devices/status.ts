import type { Device } from './devices';

export type Mode = NonNullable<Device['state']['mode']>;

export const MODE_LABELS: Record<Mode, string> = { cool: 'Cool', heat: 'Heat', fan: 'Fan', auto: 'Auto' };

/** One line about a device. `pending` is the power someone just asked for. */
export function statusText({ online, state }: Device, pending?: boolean): string {
  if (pending !== undefined) return pending ? 'Turning on…' : 'Turning off…';
  // Offline is about reaching the device, not about whether it is on.
  if (!online) return `Offline · last seen ${state.power ? 'on' : 'off'}`;
  if (!state.power) return 'Off';
  const details = ['On'];
  if (state.brightness !== undefined) details.push(`${state.brightness}%`);
  if (state.mode !== undefined) details.push(MODE_LABELS[state.mode]);
  if (state.target_temp !== undefined) details.push(`${state.target_temp}°`);
  return details.join(' · ');
}
