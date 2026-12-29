import { Ionicons } from '@expo/vector-icons';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { CircularTempSlider } from '@/components/device/CircularTempSlider';
import { IntensitySlider } from '@/components/device/IntensitySlider';
import { EmptyState } from '@/components/ui/EmptyState';
import { useToast } from '@/components/ui/Toast';
import { useTheme } from '@/hooks/useTheme';
import { haptic } from '@/utils/haptics';
import { change, usePendingValue } from './commands';
import { useDevices, type Device } from './devices';
import { ReconnectingNote } from './HomeDevices';
import { MODE_LABELS, statusText, type Mode } from './status';

/** The controls of one real device. Shows only what that device can do. */
export function DeviceScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { colors } = useTheme();
  const router = useRouter();
  const { data: devices, error, isFetching, refetch } = useDevices();
  const device = devices?.find((d) => d.id === id);

  let content: ReactNode;
  if (device) content = <Controls key={device.id} device={device} />;
  else if (devices) content = <EmptyState icon="help-circle-outline" title="This device is gone" message="It may have been removed from your home." />;
  else if (error && !isFetching) {
    content = (
      <EmptyState
        icon="cloud-offline"
        title="Can't load this device"
        message={error.message}
        ctaLabel="Try again"
        onCtaPress={() => refetch()}
      />
    );
  } else content = <ActivityIndicator color={colors.primary} accessibilityLabel="Loading device" />;

  return (
    <SafeAreaView className="flex-1 bg-background">
      <View className="flex-row items-center px-3">
        <Pressable
          onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))}
          className="w-11 h-11 items-center justify-center"
          accessibilityRole="button"
          accessibilityLabel="Back"
        >
          <Ionicons name="chevron-back" size={26} color={colors.text} />
        </Pressable>
      </View>
      <ScrollView showsVerticalScrollIndicator={false} contentContainerClassName="px-5 pb-28 gap-6">
        {content}
      </ScrollView>
    </SafeAreaView>
  );
}

function Controls({ device }: { device: Device }) {
  const pending = usePendingValue(device.id, 'power');
  const toast = useToast();
  const { colors } = useTheme();
  const on = pending ?? device.state.power ?? false;
  const can = (capability: string) => device.capabilities.includes(capability);

  return (
    <>
      <ReconnectingNote />
      <View className="flex-row items-center justify-between">
        <View className="flex-1">
          <Text className="text-text font-bold text-2xl" accessibilityRole="header">
            {device.name}
          </Text>
          <Text className="text-textSecondary text-sm">{statusText(device, pending)}</Text>
        </View>
        <Pressable
          onPress={() => {
            haptic('medium');
            change(device, 'power', !on, (message) => toast.error(message));
          }}
          accessibilityRole="switch"
          accessibilityLabel="Power"
          accessibilityState={{ checked: on }}
          className={`w-12 h-12 rounded-full items-center justify-center ${on ? 'bg-primary' : 'bg-surface border border-border'}`}
        >
          <Ionicons name="power" size={22} color={on ? 'white' : colors.textSecondary} />
        </Pressable>
      </View>
      {device.type === 'light' ? (
        <Image
          source={require('@/assets/images/lamplight.jpg')}
          resizeMode="cover"
          className={`w-full h-72 rounded-3xl ${on ? '' : 'opacity-30'}`}
          accessible={false}
        />
      ) : null}
      {can('brightness') ? <Brightness device={device} /> : null}
      {can('target_temp') ? <TargetTemperature device={device} /> : null}
      {can('mode') ? <Modes device={device} /> : null}
    </>
  );
}

function Brightness({ device }: { device: Device }) {
  const toast = useToast();
  const pending = usePendingValue(device.id, 'brightness');
  const [dragged, setDragged] = useState<number | null>(null);
  const value = dragged ?? pending ?? device.state.brightness ?? 100;
  return (
    <View className="gap-3">
      <View className="flex-row items-center justify-between">
        <Text className="text-text font-semibold text-lg">Intensity</Text>
        <Text className="text-text font-bold text-base">{value}%</Text>
      </View>
      <IntensitySlider
        value={value}
        min={1}
        onChange={setDragged}
        onRelease={(next) => {
          setDragged(null);
          change(device, 'brightness', next, (message) => toast.error(message));
        }}
      />
    </View>
  );
}

function TargetTemperature({ device }: { device: Device }) {
  const toast = useToast();
  const pending = usePendingValue(device.id, 'target_temp');
  const value = pending ?? device.state.target_temp ?? 24;
  const set = (next: number) => change(device, 'target_temp', next, (message) => toast.error(message));
  return (
    <View className="items-center gap-4">
      <CircularTempSlider min={16} max={30} value={value} onRelease={set} />
      <View className="flex-row gap-6">
        <StepButton icon="remove" label="Cooler" disabled={value <= 16} onPress={() => set(value - 1)} />
        <StepButton icon="add" label="Warmer" disabled={value >= 30} onPress={() => set(value + 1)} />
      </View>
    </View>
  );
}

function StepButton({ icon, label, disabled, onPress }: {
  icon: 'add' | 'remove';
  label: string;
  disabled: boolean;
  onPress: () => void;
}) {
  const { colors } = useTheme();
  return (
    <Pressable
      disabled={disabled}
      onPress={() => {
        haptic('selection');
        onPress();
      }}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      className={`w-14 h-14 rounded-full bg-surface items-center justify-center ${disabled ? 'opacity-40' : ''}`}
    >
      <Ionicons name={icon} size={24} color={colors.text} />
    </Pressable>
  );
}

const MODE_ICONS = { cool: 'snow-outline', heat: 'flame-outline', fan: 'leaf-outline', auto: 'sync-outline' } as const;

function Modes({ device }: { device: Device }) {
  const toast = useToast();
  const { colors } = useTheme();
  const pending = usePendingValue(device.id, 'mode');
  const selected = pending ?? device.state.mode;
  const modes: Mode[] = device.options.mode ?? [];
  return (
    <View className="gap-3">
      <Text className="text-text font-semibold text-lg">Mode</Text>
      <View className="flex-row gap-3" accessibilityRole="radiogroup">
        {modes.map((mode) => {
          const active = mode === selected;
          return (
            <Pressable
              key={mode}
              onPress={() => {
                haptic('selection');
                if (!active) change(device, 'mode', mode, (message) => toast.error(message));
              }}
              accessibilityRole="radio"
              accessibilityLabel={MODE_LABELS[mode]}
              accessibilityState={{ checked: active }}
              className={`flex-1 items-center py-4 rounded-2xl ${active ? 'bg-primary' : 'bg-surface'}`}
            >
              <Ionicons name={MODE_ICONS[mode]} size={22} color={active ? 'white' : colors.text} />
              <Text className={`text-xs mt-2 ${active ? 'text-white' : 'text-text'}`}>{MODE_LABELS[mode]}</Text>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}
