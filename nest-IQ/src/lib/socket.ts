import { apiUrl } from './api';
import type { components } from './api-types';

export type LiveEvent = components['schemas']['LiveEvent'];

type Options = {
  /** Called with the refused token when the server would not accept one. */
  getToken: (refused?: string) => Promise<string>;
  onEvent: (event: LiveEvent) => void;
  onConnected: (connected: boolean) => void;
};

const UNAUTHORIZED = 4401;
const READY_TIMEOUT_MS = 10_000;
const MAX_WAIT_MS = 30_000;

/** Keeps one WebSocket open, reconnecting until it is stopped. */
export function openSocket({ getToken, onEvent, onConnected }: Options) {
  let socket: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let failures = 0;
  let refused: string | undefined;
  // Every connection gets a number. Anything from an older one is ignored.
  let latest = 0;

  function drop() {
    latest++;
    clearTimeout(timer);
    socket?.close();
    socket = null;
    onConnected(false);
  }

  function retryLater() {
    // Waits grow, and are random so that phones do not all return at once.
    const longest = Math.min(MAX_WAIT_MS, 1000 * 2 ** failures++);
    timer = setTimeout(connect, longest / 2 + (Math.random() * longest) / 2);
  }

  async function connect() {
    drop();
    const mine = latest;
    let token: string;
    try {
      token = await getToken(refused);
    } catch {
      if (mine === latest) retryLater();
      return;
    }
    if (mine !== latest) return;

    const ws = new WebSocket(`${apiUrl().replace(/^http/, 'ws')}/v1/ws`);
    socket = ws;
    let ready = false;
    timer = setTimeout(() => {
      drop();
      retryLater();
    }, READY_TIMEOUT_MS);

    ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token }));
    ws.onmessage = ({ data }) => {
      if (mine !== latest) return;
      let event: LiveEvent;
      try {
        event = JSON.parse(data);
      } catch {
        return;
      }
      if (event.type === 'ready') {
        ready = true;
        failures = 0;
        refused = undefined;
        clearTimeout(timer);
        onConnected(true);
      }
      // Comes before the real close, which some hosting proxies pass on late
      // and without its code.
      if (event.type === 'closing') return ended(event.code);
      onEvent(event);
    };
    ws.onclose = ({ code }) => ended(code);

    function ended(code?: number) {
      if (mine !== latest) return;
      drop();
      if (code === UNAUTHORIZED) {
        refused = token;
        // Normal every 15 minutes: the token expired while connected.
        if (ready) return void connect();
      }
      retryLater();
    }
  }

  void connect();
  return {
    reconnect: () => {
      failures = 0;
      void connect();
    },
    close: drop,
  };
}
