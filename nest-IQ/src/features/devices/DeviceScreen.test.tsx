import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { GestureHandlerRootView } from 'react-native-gesture-handler';
import { ringPosition } from '@/components/device/CircularTempSlider';
import { ToastProvider } from '@/components/ui/Toast';
import { authRequest } from '@/src/lib/session';
import type { LiveEvent } from '@/src/lib/socket';
import { DeviceScreen } from './DeviceScreen';
import type { Device } from './devices';
import { startLiveUpdates } from './live';

let mockId = 'light';
jest.mock('expo-router', () => ({
  useRouter: () => ({ canGoBack: () => true, back: jest.fn() }),
  useLocalSearchParams: () => ({ id: mockId }),
}));
let mockCount = 0;
jest.mock('expo-crypto', () => ({ randomUUID: () => `key-${++mockCount}` }));
jest.mock('@/utils/haptics', () => ({ haptic: jest.fn() }));
jest.mock('@/src/lib/session', () => ({ authRequest: jest.fn(), getAccessToken: jest.fn() }));
let mockEmit: (e: LiveEvent) => void;
jest.mock('@/src/lib/socket', () => ({
  openSocket: (o: { onEvent: typeof mockEmit; onConnected: (c: boolean) => void }) => {
    mockEmit = o.onEvent;
    o.onConnected(true);
    return { reconnect: jest.fn(), close: jest.fn() };
  },
}));

const light: Device = {
  id: 'light', home_id: 'h1', type: 'light', name: 'Lamp', capabilities: ['power', 'brightness'], options: {},
  state: { power: true, brightness: 40 }, online: true, version: 1,
};
const ac: Device = {
  id: 'ac', home_id: 'h1', type: 'ac', name: 'Bedroom AC', capabilities: ['power', 'target_temp', 'mode'],
  options: { mode: ['cool', 'fan'] }, state: { power: true, target_temp: 24, mode: 'cool' }, online: true, version: 1,
};
let stop: () => void;
const sent = () =>
  jest.mocked(authRequest).mock.calls.filter(([path]) => path.endsWith('/commands')).map(([path, o]) => [path, o!.body]);

async function open(id: string) {
  mockId = id;
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity } } });
  stop = startLiveUpdates(client);
  await render(
    <QueryClientProvider client={client}>
      <GestureHandlerRootView>
        <ToastProvider>
          <DeviceScreen />
        </ToastProvider>
      </GestureHandlerRootView>
    </QueryClientProvider>,
  );
}
const emit = (e: LiveEvent) =>
  act(async () => {
    mockEmit(e);
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
const nudge = (label: string, actionName: string) =>
  fireEvent(screen.getByLabelText(label), 'accessibilityAction', { nativeEvent: { actionName } });

beforeEach(() => {
  jest.mocked(authRequest).mockReset().mockImplementation(async (path) => {
    if (path === '/v1/homes') return { homes: [{ id: 'h1' }] };
    if (path.endsWith('/commands')) return { id: 'c1', device_id: mockId, status: 'pending' };
    return { devices: [light, ac] };
  });
});
afterEach(async () => act(async () => stop()));

it('dims a light, then goes back when it does not answer', async () => {
  await open('light');
  expect(await screen.findByText('40%')).toBeTruthy();
  await nudge('Intensity', 'increment');
  expect(screen.getByText('50%')).toBeTruthy();
  expect(sent()).toEqual([['/v1/devices/light/commands', { capability: 'brightness', value: 50 }]]);
  await emit({ type: 'command.result', command_id: 'c1', device_id: 'light', status: 'failed', error: 'timeout' });
  expect(screen.getByText('40%')).toBeTruthy();
  expect(screen.getByText("Lamp didn't respond.")).toBeTruthy();
});

it('shows a light nothing it cannot do', async () => {
  await open('light');
  await screen.findByText('Lamp');
  expect(screen.queryByText('Mode')).toBeNull();
  expect(screen.queryByLabelText('Target temperature')).toBeNull();
});

it('sets the temperature of an AC', async () => {
  await open('ac');
  expect(await screen.findByText('On · Cool · 24°')).toBeTruthy();
  await fireEvent.press(screen.getByRole('button', { name: 'Cooler' }));
  expect(screen.getByText('23°')).toBeTruthy();
  await nudge('Target temperature', 'decrement');
  expect(screen.getByText('22°')).toBeTruthy();
  expect(sent().at(-1)).toEqual(['/v1/devices/ac/commands', { capability: 'target_temp', value: 22 }]);
});

it('stops at 16 and 30 degrees', async () => {
  await open('ac');
  await screen.findByText('24°');
  await emit({ type: 'device.state', device_id: 'ac', state: { ...ac.state, target_temp: 16 }, version: 2 });
  expect(screen.getByRole('button', { name: 'Cooler' })).toBeDisabled();
  await nudge('Target temperature', 'decrement');
  expect(sent()).toEqual([]);
  await emit({ type: 'device.state', device_id: 'ac', state: { ...ac.state, target_temp: 30 }, version: 3 });
  expect(screen.getByRole('button', { name: 'Warmer' })).toBeDisabled();
});

it('offers only the modes this AC has', async () => {
  await open('ac');
  expect(await screen.findByRole('radio', { name: 'Cool' })).toBeChecked();
  expect(screen.queryByRole('radio', { name: 'Heat' })).toBeNull();
  await fireEvent.press(screen.getByRole('radio', { name: 'Fan' }));
  expect(screen.getByRole('radio', { name: 'Fan' })).toBeChecked();
  expect(sent()).toEqual([['/v1/devices/ac/commands', { capability: 'mode', value: 'fan' }]]);
});

it('says so when the device is gone', async () => {
  await open('removed');
  expect(await screen.findByText('This device is gone')).toBeTruthy();
});

it.each([
  ['bottom left, the start', -1, 1, 0],
  ['left', -1, 0, 1 / 6],
  ['top', 0, -1, 0.5],
  ['right', 1, 0, 5 / 6],
  ['bottom right, the end', 1, 1, 1],
  ['in the gap, nearer the start', -0.2, 1, 0],
  ['in the gap, nearer the end', 0.2, 1, 1],
])('reads a touch at the %s of the dial', (_, dx, dy, want) => {
  expect(ringPosition(dx, dy)).toBeCloseTo(want);
});
