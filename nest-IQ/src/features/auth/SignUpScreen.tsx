import { zodResolver } from '@hookform/resolvers/zod';
import { Ionicons } from '@expo/vector-icons';
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { useController, useForm } from 'react-hook-form';
import { Pressable, Text, View } from 'react-native';
import { BottomSheet } from '@/components/ui/BottomSheet';
import { Button } from '@/components/ui/Button';
import { signUp } from '@/src/lib/session';
import { AuthScreen, SwitchScreen } from './AuthScreen';
import { FormField } from './FormField';
import { signUpSchema, type SignUpValues } from './schemas';
import { showServerError } from './serverError';

export function SignUpScreen() {
  const router = useRouter();
  const [enter, setEnter] = useState<(() => void) | null>(null);
  const { control, handleSubmit, setError, formState } = useForm<SignUpValues>({
    resolver: zodResolver(signUpSchema),
    defaultValues: { name: '', email: '', password: '', terms: false },
  });
  const terms = useController({ control, name: 'terms' });

  const submit = handleSubmit(async ({ name, email, password }) => {
    try {
      const openApp = await signUp(name, email, password);
      setEnter(() => openApp);
    } catch (error) {
      showServerError(error, setError, ['name', 'email', 'password']);
    }
  });

  const { errors, isSubmitting } = formState;
  return (
    <AuthScreen title="Sign Up" subtitle="Create an account to control your smart home." error={errors.root?.message}>
      <View className="gap-4">
        <FormField control={control} name="name" label="Full Name" placeholder="Alex Doe" autoComplete="name" textContentType="name" />
        <FormField
          control={control}
          name="email"
          label="Email"
          placeholder="you@example.com"
          keyboardType="email-address"
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="email"
          textContentType="username"
        />
        <FormField
          control={control}
          name="password"
          label="Password"
          placeholder="At least 8 characters"
          secureTextEntry
          autoCapitalize="none"
          autoComplete="new-password"
          textContentType="newPassword"
        />
      </View>

      <Pressable
        onPress={() => terms.field.onChange(!terms.field.value)}
        accessibilityRole="checkbox"
        accessibilityLabel="I accept the terms & conditions"
        accessibilityState={{ checked: terms.field.value }}
        className="flex-row items-center mt-4 h-11"
      >
        <View
          className={`w-5 h-5 rounded-md mr-2 items-center justify-center ${terms.field.value ? 'bg-primary' : 'border border-border'}`}
        >
          {terms.field.value ? <Ionicons name="checkmark" size={14} color="white" /> : null}
        </View>
        <Text className="text-textSecondary text-sm">I accept the terms & conditions</Text>
      </Pressable>
      {errors.terms ? <Text className="text-error text-sm">{errors.terms.message}</Text> : null}

      <View className="mt-6">
        <Button label="Sign Up" onPress={() => void submit()} loading={isSubmitting} />
      </View>
      <SwitchScreen
        question="Already have an account?"
        action="Sign In"
        onPress={() => router.replace('/(auth)/sign-in')}
      />

      <BottomSheet visible={enter !== null} onClose={() => enter?.()}>
        <View className="items-center pt-2">
          <View className="w-24 h-24 rounded-full bg-primary/15 items-center justify-center">
            <View className="w-16 h-16 rounded-full bg-primary items-center justify-center">
              <Ionicons name="checkmark" size={36} color="white" />
            </View>
          </View>
          <Text className="text-text text-xl font-bold mt-5">Congratulations!</Text>
          <Text className="text-textSecondary text-sm mt-2 text-center">
            Your account has been created successfully.
          </Text>
          <View className="w-full mt-8">
            <Button label="Get Started" onPress={() => enter?.()} />
          </View>
        </View>
      </BottomSheet>
    </AuthScreen>
  );
}
