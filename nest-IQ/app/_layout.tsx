import '../global.css';

import { Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { GestureHandlerRootView } from 'react-native-gesture-handler';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { Poppins_400Regular, Poppins_500Medium, Poppins_600SemiBold, Poppins_700Bold, useFonts, } from '@expo-google-fonts/poppins';
import { View } from 'react-native';
import { useTheme } from '@/hooks/useTheme';
import { AppStateProvider } from '@/hooks/useAppState';
import { DevicesProvider } from '@/hooks/useDevices';
import { RoomsProvider } from '@/hooks/useRooms';
import { ScenesProvider } from '@/hooks/useScenes';
import { ToastProvider } from '@/components/ui/Toast';
import { NotificationsProvider } from '@/hooks/useNotifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';

const queryClient = new QueryClient();

export default function RootLayout() {
  const { colors } = useTheme();
  const [loaded] = useFonts({
    Poppins_400Regular,
    Poppins_500Medium,
    Poppins_600SemiBold,
    Poppins_700Bold,
  });

  if (!loaded) {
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
                    />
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
