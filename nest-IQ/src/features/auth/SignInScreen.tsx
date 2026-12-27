import { zodResolver } from '@hookform/resolvers/zod';
import { useRouter } from 'expo-router';
import { useForm } from 'react-hook-form';
import { View } from 'react-native';
import { Button } from '@/components/ui/Button';
import { signIn, useSession } from '@/src/lib/session';
import { AuthScreen, SwitchScreen } from './AuthScreen';
import { FormField } from './FormField';
import { signInSchema, type SignInValues } from './schemas';
import { showServerError } from './serverError';

export function SignInScreen() {
  const router = useRouter();
  const expired = useSession((s) => s.ended === 'expired');
  const { control, handleSubmit, setError, formState } = useForm<SignInValues>({
    resolver: zodResolver(signInSchema),
    defaultValues: { email: '', password: '' },
  });

  // The app opens by itself once there is a session: see app/_layout.tsx.
  const submit = handleSubmit(async ({ email, password }) => {
    try {
      await signIn(email, password);
    } catch (error) {
      showServerError(error, setError, ['email', 'password']);
    }
  });

  const { errors, isSubmitting, submitCount } = formState;
  const notice = expired && submitCount === 0 ? 'Please sign in again to continue.' : undefined;
  return (
    <AuthScreen
      title="Sign In"
      subtitle="Hi! Welcome back, you’ve been missed."
      error={errors.root?.message ?? notice}
    >
      <View className="gap-4">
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
          secureTextEntry
          autoCapitalize="none"
          autoComplete="current-password"
          textContentType="password"
          onSubmitEditing={() => void submit()}
        />
      </View>
      <View className="mt-8">
        <Button label="Sign In" onPress={() => void submit()} loading={isSubmitting} />
      </View>
      <SwitchScreen
        question="Don’t have an account?"
        action="Sign Up"
        onPress={() => router.replace('/(auth)/sign-up')}
      />
    </AuthScreen>
  );
}
