import { useQuery } from '@tanstack/react-query';
import type { components } from '@/src/lib/api-types';
import { authRequest } from '@/src/lib/session';
import type { LiveEvent } from '@/src/lib/socket';

export type Device = components['schemas']['Device'];
type Home = components['schemas']['Home'];

export const DEVICES_KEY = ['devices'];

type News<T> = { value: T; version: number };
const newest = new Map<string, { state?: News<Device['state']>; online?: News<boolean> }>();

/** Remembers a live event, so a slower REST reply cannot undo it. */
export function remember(event: LiveEvent) {
  if (event.type === 'device.state') {
    newest.set(event.device_id, {
      ...newest.get(event.device_id),
      state: { value: event.state, version: event.version },
    });
  } else if (event.type === 'device.online') {
    newest.set(event.device_id, {
      ...newest.get(event.device_id),
      online: { value: event.online, version: event.version },
    });
  }
}

/** The device with any newer live news applied. */
export function withNews(device: Device): Device {
  const { state, online } = newest.get(device.id) ?? {};
  return {
    ...device,
    state: state && state.version >= device.version ? state.value : device.state,
    online: online && online.version >= device.version ? online.value : device.online,
    version: Math.max(device.version, state?.version ?? 0, online?.version ?? 0),
  };
}

export const forgetNews = () => newest.clear();

export async function fetchDevices(): Promise<Device[]> {
  const { homes } = await authRequest<{ homes: Home[] }>('/v1/homes');
  if (homes.length === 0) return [];
  // One home for now. Choosing between homes comes with Phase 2.
  const { devices } = await authRequest<{ devices: Device[] }>(`/v1/homes/${homes[0].id}/devices`);
  return devices.map(withNews);
}

export const useDevices = () => useQuery({ queryKey: DEVICES_KEY, queryFn: fetchDevices, retry: 1 });
