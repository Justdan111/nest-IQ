import { act, screen } from '@testing-library/react-native';
import { renderRouter } from 'expo-router/testing-library';
import { Text } from 'react-native';
import AuthLayout from '@/app/(auth)/_layout';
import RootLayout from '@/app/_layout';
import { useSession } from '@/src/lib/session';

jest.mock('@/global.css', () => ({}));
jest.mock('@expo-google-fonts/poppins', () => ({ useFonts: () => [true] }));
jest.mock('@/src/features/devices/live', () => ({ startLiveUpdates: () => () => {} }));
jest.mock('@/hooks/useNotifications', () => ({
  NotificationsProvider: ({ children }: { children: React.ReactNode }) => children,
}));
jest.mock('@/hooks/useScenes', () => ({
  ScenesProvider: ({ children }: { children: React.ReactNode }) => children,
}));
jest.mock('@/src/lib/session', () => ({
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  useSession: require('zustand').create(() => ({})),
  restoreSession: jest.fn(),
}));

const page = (name: string) =>
  function Page() {
    return <Text>{name}</Text>;
  };
const user = { id: 'u1', name: 'Dan', email: 'dan@example.com' };
const session = (state: Partial<ReturnType<typeof useSession.getState>>) =>
  act(async () => useSession.setState(state));

async function openApp(initialUrl = '/') {
  await renderRouter(
    {
      _layout: RootLayout,
      status: page('status'),
      onboarding: page('onboarding'),
      '(auth)/_layout': AuthLayout,
      '(auth)/welcome': page('welcome'),
      '(auth)/sign-in': page('sign in'),
      '(tabs)/index': page('home'),
      profile: page('profile'),
    },
    { initialUrl },
  );
}

beforeEach(() => useSession.setState({ status: 'loading', user: null, ended: null }));

it('opens onboarding for someone new', async () => {
  await openApp();
  await session({ status: 'signedOut' });
  expect(await screen.findByText('onboarding')).toBeTruthy();
});

it('opens home for someone who is signed in', async () => {
  await openApp();
  await session({ status: 'signedIn', user });
  expect(await screen.findByText('home')).toBeTruthy();
});

it('goes from sign-in to home, and to welcome after signing out', async () => {
  useSession.setState({ status: 'signedOut' });
  await openApp('/sign-in');
  expect(await screen.findByText('sign in')).toBeTruthy();
  await session({ status: 'signedIn', user });
  expect(await screen.findByText('home')).toBeTruthy();
  await session({ status: 'signedOut', user: null, ended: 'signedOut' });
  expect(await screen.findByText('welcome')).toBeTruthy();
  expect(screen.queryByText('home')).toBeNull();
});

it('leaves a deeper screen when the session expires', async () => {
  useSession.setState({ status: 'signedIn', user });
  await openApp('/profile');
  expect(await screen.findByText('profile')).toBeTruthy();
  await session({ status: 'signedOut', user: null, ended: 'expired' });
  expect(await screen.findByText('welcome')).toBeTruthy();
});
