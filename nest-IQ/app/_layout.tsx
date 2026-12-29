import '../global.css';

import { Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { GestureHandlerRootView } from 'react-native-gesture-handler';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { Poppins_400Regular, Poppins_500Medium, Poppins_600SemiBold, Poppins_700Bold, useFonts, } from '@expo-google-fonts/poppins';
import { useEffect } from 'react';
import { View } from 'react-native';
import { useTheme } from '@/hooks/useTheme';
import { AppStateProvider } from '@/hooks/useAppState';
import { DevicesProvider } from '@/hooks/useDevices';
import { RoomsProvider } from '@/hooks/useRooms';
import { ScenesProvider } from '@/hooks/useScenes';
import { ToastProvider } from '@/components/ui/Toast';
import { NotificationsProvider } from '@/hooks/useNotifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { startLiveUpdates } from '@/src/features/devices/live';
import { restoreSession, useSession } from '@/src/lib/session';

const queryClient = new QueryClient();

// A new route must be added here, or it opens without signing in. The API
// checks every request anyway, so this is about what people see.
const SIGNED_IN_ROUTES = [
  '(tabs)',
  'away',
  'device/[id]',
  'devices/add',
  'devices/control/ac',
  'devices/control/light',
  'devices/index',
  'notifications',
  'profile',
  'rooms/[id]',
  'rooms/index',
  'security',
  'settings',
];

export default function RootLayout() {
  const { colors } = useTheme();
  const [loaded] = useFonts({
    Poppins_400Regular,
    Poppins_500Medium,
    Poppins_600SemiBold,
    Poppins_700Bold,
  });

  const { status, ended } = useSession();
  const signedIn = status === 'signedIn';

  useEffect(() => void restoreSession(), []);
  useEffect(() => (signedIn ? startLiveUpdates(queryClient) : undefined), [signedIn]);

  if (!loaded || status === 'loading') {
    return <View style={{ flex: 1, backgroundColor: colors.background }} />;
  }

  return (
    <GestureHandlerRootView style={{ flex: 1, backgroundColor: colors.background }}>
      <SafeAreaProvider>
        <QueryClientProvider client={queryClient}>
        <AppStateProvider>
          <NotificationsProvider>
            <RoomsProvider>
              <DevicesProvider>
                <ScenesProvider>
                  <ToastProvider>
                    <StatusBar style="auto" />
                    <Stack
                      screenOptions={{
                        headerShown: false,
                        contentStyle: { backgroundColor: colors.background },
                        animation: 'fade',
                      }}
                    >
                      <Stack.Screen name="status" />
                      <Stack.Protected guard={!signedIn} redirectTo="(tabs)">
                        <Stack.Screen name="onboarding" />
                        <Stack.Screen name="(auth)" />
                      </Stack.Protected>
                      <Stack.Protected guard={signedIn} redirectTo={ended ? '(auth)' : 'onboarding'}>
                        {SIGNED_IN_ROUTES.map((name) => (
                          <Stack.Screen key={name} name={name} />
                        ))}
                      </Stack.Protected>
                    </Stack>
                  </ToastProvider>
                </ScenesProvider>
              </DevicesProvider>
            </RoomsProvider>
          </NotificationsProvider>
        </AppStateProvider>
        </QueryClientProvider>
      </SafeAreaProvider>
    </GestureHandlerRootView>
  );
}
