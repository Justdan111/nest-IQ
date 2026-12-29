import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { ToastProvider } from '@/components/ui/Toast';
import { ApiError } from '@/src/lib/api';
import { authRequest } from '@/src/lib/session';
import type { LiveEvent } from '@/src/lib/socket';
import { HomeDevices } from './HomeDevices';
import { startLiveUpdates, useLive } from './live';
import type { Device } from './devices';

const mockPush = jest.fn();
jest.mock('expo-router', () => ({ useRouter: () => ({ push: mockPush }) }));
jest.mock('expo-crypto', () => ({ randomUUID: () => 'key' }));
jest.mock('@/utils/haptics', () => ({ haptic: jest.fn() }));
jest.mock('@/src/lib/session', () => ({ authRequest: jest.fn(), getAccessToken: jest.fn() }));
let mockEmit: (e: LiveEvent) => void;
const mockSocket = { reconnect: jest.fn(), close: jest.fn() };
jest.mock('@/src/lib/socket', () => ({
  openSocket: (o: { onEvent: typeof mockEmit; onConnected: (c: boolean) => void }) => {
    mockEmit = o.onEvent;
    o.onConnected(true);
    return mockSocket;
  },
}));

const lamp: Device = {
  id: 'd1', home_id: 'h1', type: 'light', name: 'Lamp', capabilities: ['power'], options: {},
  state: { power: false }, online: true, version: 1,
};
let devices: Device[];
let stop: () => void;
let client: QueryClient;

async function open() {
  client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity, retryDelay: 0 } } });
  stop = startLiveUpdates(client);
  await render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        <HomeDevices />
      </ToastProvider>
    </QueryClientProvider>,
  );
}
// TanStack Query tells components about new data one tick later.
const emit = (e: LiveEvent) =>
  act(async () => {
    mockEmit(e);
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
const toggle = () => screen.getByRole('switch', { name: 'Lamp' });

beforeEach(() => {
  devices = [lamp];
  jest.mocked(authRequest).mockImplementation(async (path) => {
    if (path === '/v1/homes') return { homes: [{ id: 'h1' }] };
    if (path.endsWith('/commands')) return { id: 'c1', device_id: 'd1', status: 'pending' };
    return { devices };
  });
});
afterEach(async () => act(async () => stop()));

it('shows a change made on another phone', async () => {
  await open();
  await screen.findByText('Lamp');
  expect(toggle()).not.toBeChecked();
  await emit({ type: 'device.state', device_id: 'd1', state: { power: true }, version: 2 });
  expect(toggle()).toBeChecked();
});

it('switches at once, then rolls back with a reason', async () => {
  await open();
  await screen.findByText('Lamp');
  await fireEvent.press(toggle());
  expect(toggle()).toBeChecked();
  expect(screen.getByText('Turning on…')).toBeTruthy();
  await emit({ type: 'command.result', command_id: 'c1', device_id: 'd1', status: 'failed', error: 'offline' });
  await emit({ type: 'device.online', device_id: 'd1', online: false, version: 2 });
  expect(toggle()).not.toBeChecked();
  expect(screen.getByText('Lamp is offline.')).toBeTruthy();
  expect(screen.getByText('Offline · last seen off')).toBeTruthy();
});

it('catches up when the connection returns', async () => {
  await open();
  await screen.findByText('Lamp');
  await act(async () => useLive.setState({ connected: false }));
  expect(screen.getByText('Reconnecting. This may be out of date.')).toBeTruthy();
  devices = [{ ...lamp, state: { power: true }, version: 5 }];
  await act(async () => useLive.setState({ connected: true }));
  await emit({ type: 'ready' });
  expect(await screen.findByRole('switch', { name: 'Lamp', checked: true })).toBeTruthy();
  expect(screen.queryByText('Reconnecting. This may be out of date.')).toBeNull();
});

it('explains a failed load and recovers', async () => {
  const working = jest.mocked(authRequest).getMockImplementation()!;
  jest.mocked(authRequest).mockRejectedValue(new ApiError('unreachable', "Can't reach the server."));
  await open();
  expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
  jest.mocked(authRequest).mockImplementation(working);
  await fireEvent.press(screen.getByText('Try again'));
  expect(await screen.findByText('Lamp')).toBeTruthy();
});

it('says so when there are no devices', async () => {
  devices = [];
  await open();
  expect(await screen.findByText('No devices yet')).toBeTruthy();
});

it('leaves nothing behind for the next account', async () => {
  await open();
  await screen.findByText('Lamp');
  await act(async () => stop());
  expect(client.getQueryData(['devices'])).toBeUndefined();
});

it('opens the controls of a device', async () => {
  devices = [{ ...lamp, state: { power: true, brightness: 40 } }];
  await open();
  await fireEvent.press(await screen.findByRole('button', { name: 'Lamp, On · 40%' }));
  expect(mockPush).toHaveBeenCalledWith('/device/d1');
});
