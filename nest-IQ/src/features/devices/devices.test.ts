import { fetchDevices, forgetNews, remember, withNews, type Device } from './devices';
import { authRequest } from '@/src/lib/session';

jest.mock('@/src/lib/session', () => ({ authRequest: jest.fn() }));

const lamp = (over: Partial<Device> = {}): Device => ({
  id: 'd1', home_id: 'h1', type: 'light', name: 'Lamp', capabilities: ['power'], options: {},
  state: { power: false }, online: true, version: 3, ...over,
});

beforeEach(forgetNews);

it('applies newer news and ignores older news', () => {
  remember({ type: 'device.state', device_id: 'd1', state: { power: true }, version: 4 });
  expect(withNews(lamp())).toMatchObject({ state: { power: true }, version: 4 });
  expect(withNews(lamp({ version: 5 }))).toMatchObject({ state: { power: false }, version: 5 });
});

it('applies both events of one change, which share a version', () => {
  remember({ type: 'device.online', device_id: 'd1', online: true, version: 4 });
  remember({ type: 'device.state', device_id: 'd1', state: { power: true }, version: 4 });
  expect(withNews(lamp({ online: false }))).toMatchObject({ online: true, state: { power: true } });
});

it('does not bring back an old offline report with a newer state', () => {
  remember({ type: 'device.online', device_id: 'd1', online: false, version: 3 });
  remember({ type: 'device.state', device_id: 'd1', state: { power: true }, version: 6 });
  expect(withNews(lamp({ online: true, version: 5 }))).toMatchObject({ online: true, state: { power: true }, version: 6 });
});

it('keeps an event that arrives while the list is still loading', async () => {
  jest.mocked(authRequest).mockImplementation(async (path) => {
    if (path === '/v1/homes') return { homes: [{ id: 'h1' }] };
    remember({ type: 'device.state', device_id: 'd1', state: { power: true }, version: 4 });
    return { devices: [lamp()] };
  });
  expect((await fetchDevices())[0].state.power).toBe(true);
});
