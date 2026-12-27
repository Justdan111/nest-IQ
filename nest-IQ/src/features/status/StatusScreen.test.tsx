import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react-native';
import { ApiError, getHealth } from '@/src/lib/api';
import { StatusScreen } from './StatusScreen';

jest.mock('@/src/lib/api', () => ({
  ...jest.requireActual('@/src/lib/api'),
  getHealth: jest.fn(),
}));
jest.mock('expo-router', () => ({ useRouter: () => ({ back: jest.fn() }) }));

const mockGetHealth = jest.mocked(getHealth);

async function renderScreen() {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity } } });
  await render(
    <QueryClientProvider client={client}>
      <StatusScreen />
    </QueryClientProvider>,
  );
}

beforeEach(() => mockGetHealth.mockReset());

it('shows that it is checking', async () => {
  mockGetHealth.mockReturnValue(new Promise(() => {}));
  await renderScreen();
  expect(screen.getByText('Checking…')).toBeTruthy();
});

it('shows the server response', async () => {
  mockGetHealth.mockResolvedValue({ status: 'ok' });
  await renderScreen();
  expect(await screen.findByText('Server is running')).toBeTruthy();
  expect(screen.getByText('status: ok')).toBeTruthy();
});

it('explains a failure and recovers on retry', async () => {
  mockGetHealth.mockRejectedValueOnce(new ApiError('unreachable', "Can't reach the server."));
  mockGetHealth.mockResolvedValue({ status: 'ok' });
  await renderScreen();
  expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
  await fireEvent.press(screen.getByText('Try again'));
  expect(await screen.findByText('Server is running')).toBeTruthy();
});
