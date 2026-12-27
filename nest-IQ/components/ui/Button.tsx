import { Pressable, Text, ActivityIndicator, View } from 'react-native';
import type { PressableProps } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useTheme } from '@/hooks/useTheme';

type Variant = 'primary' | 'outline' | 'ghost';

type Props = Omit<PressableProps, 'children'> & {
  label: string;
  variant?: Variant;
  loading?: boolean;
  icon?: keyof typeof Ionicons.glyphMap;
  fullWidth?: boolean;
};

export function Button({
  label,
  variant = 'primary',
  loading,
  icon,
  fullWidth = true,
  disabled,
  ...rest
}: Props) {
  const { colors } = useTheme();
  const contentColor = variant === 'primary' ? 'white' : colors.primary;
  const base = 'rounded-full py-4 items-center justify-center flex-row';
  const styles: Record<Variant, { bg: string; text: string }> = {
    primary: { bg: 'bg-primary active:bg-primaryDark', text: 'text-white' },
    outline: {
      bg: 'border border-primary bg-transparent active:bg-primary/10',
      text: 'text-primary',
    },
    ghost: { bg: 'bg-transparent', text: 'text-text' },
  };

  return (
    <Pressable
      disabled={disabled || loading}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: !!(disabled || loading), busy: !!loading }}
      className={`${base} ${styles[variant].bg} ${fullWidth ? 'w-full' : ''} ${disabled ? 'opacity-50' : ''}`}
      {...rest}
    >
      {loading ? (
        <ActivityIndicator color={contentColor} />
      ) : (
        <View className="flex-row items-center gap-2">
          {icon ? (
            <Ionicons
              name={icon}
              size={18}
              color={contentColor}
            />
          ) : null}
          <Text className={`${styles[variant].text} font-semibold text-base`}>
            {label}
          </Text>
        </View>
      )}
    </Pressable>
  );
}
