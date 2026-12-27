import type { ReactNode } from 'react';
import { KeyboardAvoidingView, Pressable, ScrollView, Text, View } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useRouter } from 'expo-router';
import { SafeAreaView } from 'react-native-safe-area-context';
import { useTheme } from '@/hooks/useTheme';

type Props = { title: string; subtitle: string; error?: string; children: ReactNode };

/** The frame shared by sign-up and sign-in. */
export function AuthScreen({ title, subtitle, error, children }: Props) {
  const router = useRouter();
  const { colors } = useTheme();
  return (
    <SafeAreaView className="flex-1 bg-background">
      <Pressable
        onPress={() => (router.canGoBack() ? router.back() : router.replace('/(auth)/welcome'))}
        accessibilityRole="button"
        accessibilityLabel="Back"
        className="w-11 h-11 ml-2 items-center justify-center"
      >
        <Ionicons name="chevron-back" size={26} color={colors.text} />
      </Pressable>
      <KeyboardAvoidingView behavior="padding" style={{ flex: 1 }}>
        <ScrollView
          className="flex-1 px-5"
          contentContainerStyle={{ paddingBottom: 40 }}
          keyboardShouldPersistTaps="handled"
        >
          <Text className="text-text text-3xl font-bold pt-6">{title}</Text>
          <Text className="text-textSecondary text-base mt-2 mb-8">{subtitle}</Text>
          {error ? (
            <View className="flex-row items-center bg-error/15 rounded-xl p-4 mb-4 gap-3" accessibilityRole="alert">
              <Ionicons name="alert-circle" size={20} color={colors.error} />
              <Text className="flex-1 text-text text-sm">{error}</Text>
            </View>
          ) : null}
          {children}
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

export function SwitchScreen({ question, action, onPress }: { question: string; action: string; onPress: () => void }) {
  return (
    <View className="flex-row items-center justify-center mt-2">
      <Text className="text-textSecondary text-sm">{question}</Text>
      <Pressable onPress={onPress} accessibilityRole="link" className="h-11 justify-center px-1">
        <Text className="text-primary text-sm font-medium">{action}</Text>
      </Pressable>
    </View>
  );
}
