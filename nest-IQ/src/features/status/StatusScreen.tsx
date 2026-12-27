import { ActivityIndicator, Pressable, Text, View } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useQuery } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { SafeAreaView } from 'react-native-safe-area-context';
import { Button } from '@/components/ui/Button';
import { useTheme } from '@/hooks/useTheme';
import { getHealth } from '@/src/lib/api';

export function StatusScreen() {
  const router = useRouter();
  const { colors } = useTheme();
  const { data, error, isFetching, refetch } = useQuery({
    queryKey: ['health'],
    queryFn: getHealth,
    retry: false,
  });

  return (
    <SafeAreaView className="flex-1 bg-background">
      <View className="flex-row items-center px-2 py-1">
        <Pressable
          onPress={() => router.back()}
          accessibilityRole="button"
          accessibilityLabel="Back"
          className="w-11 h-11 items-center justify-center"
        >
          <Ionicons name="chevron-back" size={26} color={colors.text} />
        </Pressable>
        <Text className="text-text font-poppins-semibold text-lg ml-1">Server status</Text>
      </View>

      <View className="flex-1 justify-center px-5 gap-6">
        <View className="bg-surface border border-border rounded-3xl p-6 items-center gap-3">
          {isFetching ? (
            <>
              <ActivityIndicator color={colors.primary} />
              <Text className="text-textSecondary font-poppins text-base">Checking…</Text>
            </>
          ) : error ? (
            <>
              <Ionicons name="cloud-offline" size={40} color={colors.error} />
              <Text className="text-text font-poppins-semibold text-xl text-center">{error.message}</Text>
              <Text className="text-textSecondary font-poppins text-sm text-center">
                Check that the API is running and this phone is on the same Wi-Fi.
              </Text>
            </>
          ) : (
            <>
              <Ionicons name="checkmark-circle" size={40} color={colors.primary} />
              <Text className="text-text font-poppins-semibold text-xl">Server is running</Text>
              <Text className="text-textSecondary font-poppins text-sm">{`status: ${data?.status}`}</Text>
            </>
          )}
        </View>
        <Button
          label={error ? 'Try again' : 'Check again'}
          onPress={() => refetch()}
          disabled={isFetching}
        />
      </View>
    </SafeAreaView>
  );
}
