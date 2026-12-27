import { Stack } from 'expo-router';
import { useTheme } from '@/hooks/useTheme';

// The screen to show when someone is sent here after signing out.
export const unstable_settings = { anchor: 'welcome' };

export default function AuthLayout() {
  const { colors } = useTheme();
  return (
    <Stack
      screenOptions={{
        headerShown: false,
        contentStyle: { backgroundColor: colors.background },
      }}
    >
      <Stack.Screen name="welcome" />
    </Stack>
  );
}
