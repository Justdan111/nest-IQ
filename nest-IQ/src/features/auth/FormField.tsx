import { useState } from 'react';
import { Pressable, Text, TextInput, View, type TextInputProps } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useController, type Control, type FieldValues, type Path } from 'react-hook-form';
import { useTheme } from '@/hooks/useTheme';

type Props<T extends FieldValues> = Omit<TextInputProps, 'value' | 'onChangeText'> & {
  control: Control<T>;
  name: Path<T>;
  label: string;
};

/** A labelled text input connected to a form. Passwords get a show button. */
export function FormField<T extends FieldValues>({ control, name, label, secureTextEntry, ...input }: Props<T>) {
  const { colors } = useTheme();
  const {
    field: { ref, value, onChange, onBlur },
    fieldState,
  } = useController({ control, name });
  const [hidden, setHidden] = useState(true);
  const error = fieldState.error?.message;

  return (
    <View>
      <Text className="text-textSecondary text-sm mb-2">{label}</Text>
      <View className={`flex-row items-center bg-surface border rounded-xl pl-4 ${error ? 'border-error' : 'border-border'}`}>
        <TextInput
          ref={ref}
          value={value}
          onChangeText={onChange}
          onBlur={onBlur}
          accessibilityLabel={label}
          accessibilityHint={error}
          placeholderTextColor={colors.textMuted}
          secureTextEntry={secureTextEntry && hidden}
          className="flex-1 text-text py-3 pr-4 text-base"
          {...input}
        />
        {secureTextEntry ? (
          <Pressable
            onPress={() => setHidden((v) => !v)}
            accessibilityRole="button"
            accessibilityLabel={hidden ? 'Show password' : 'Hide password'}
            className="w-11 h-11 items-center justify-center"
          >
            <Ionicons name={hidden ? 'eye-outline' : 'eye-off-outline'} size={20} color={colors.textSecondary} />
          </Pressable>
        ) : null}
      </View>
      {error ? (
        <Text className="text-error text-sm mt-1" accessibilityLiveRegion="polite">
          {error}
        </Text>
      ) : null}
    </View>
  );
}
