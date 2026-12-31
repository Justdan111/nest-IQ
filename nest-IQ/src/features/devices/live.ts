import type { QueryClient } from '@tanstack/react-query';
import { AppState } from 'react-native';
import { create } from 'zustand';
import { getAccessToken } from '@/src/lib/session';
import { openSocket, type LiveEvent } from '@/src/lib/socket';
import { DEVICES_KEY, forgetNews, remember, withNews, type Device } from './devices';
import { cancelChanges, onCommandResult, setOnSilence } from './commands';

export const useLive = create<{ connected: boolean }>()(() => ({ connected: false }));

/** Keeps devices up to date while someone is signed in. Returns a stop function. */
export function startLiveUpdates(queryClient: QueryClient) {
  function onEvent(event: LiveEvent) {
    switch (event.type) {
      case 'ready':
        // Fetch only now: anything that changes from here on arrives as an event.
        void queryClient.invalidateQueries({ queryKey: DEVICES_KEY });
        break;
      case 'device.state':
      case 'device.online':
        remember(event);
        queryClient.setQueryData<Device[]>(DEVICES_KEY, (devices) => devices?.map(withNews));
        break;
      case 'command.result':
        onCommandResult(event.command_id, event);
        break;
    }
  }

  const socket = openSocket({
    getToken: getAccessToken,
    onEvent,
    onConnected: (connected) => useLive.setState({ connected }),
  });

  setOnSilence(({ deviceId, capability, value, version }) => {
    // The connection may be dead without knowing it, so start a new one.
    socket.reconnect();
    const device = queryClient.getQueryData<Device[]>(DEVICES_KEY)?.find((d) => d.id === deviceId);
    return !!device && device.version > version && device.state[capability] === value;
  });

  // The system closes connections of apps in the background without telling us.
  let away = AppState.currentState === 'background';
  const appState = AppState.addEventListener('change', (state) => {
    if (state === 'background') {
      away = true;
      socket.close();
    } else if (state === 'active' && away) {
      away = false;
      socket.reconnect();
    }
  });

  return () => {
    appState.remove();
    socket.close();
    setOnSilence(() => false);
    cancelChanges();
    forgetNews();
    queryClient.clear(); // the next account must not see this one's home
  };
}
