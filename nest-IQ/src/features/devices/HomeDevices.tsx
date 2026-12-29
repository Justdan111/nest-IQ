import { useRouter } from 'expo-router';
import { ActivityIndicator, Pressable, Text, View } from 'react-native';
import { EmptyState } from '@/components/ui/EmptyState';
import { LabeledToggle } from '@/components/ui/DeviceToggleRow';
import { useToast } from '@/components/ui/Toast';
import { useTheme } from '@/hooks/useTheme';
import { useDevices, type Device } from './devices';
import { useLive } from './live';
import { change, usePendingValue } from './commands';
import { statusText } from './status';

/** The real devices in the home, with live state. */
export function HomeDevices() {
  const { colors } = useTheme();
  const { data: devices, error, isFetching, refetch } = useDevices();

  if (!devices) {
    if (error && !isFetching) {
      return (
        <EmptyState
          icon="cloud-offline"
          title="Can't load your devices"
          message={error.message}
          ctaLabel="Try again"
          onCtaPress={() => refetch()}
        />
      );
    }
    return (
      <View className="bg-surface rounded-2xl p-5 items-center" accessibilityLabel="Loading devices">
        <ActivityIndicator color={colors.primary} />
      </View>
    );
  }
  if (devices.length === 0) {
    return <EmptyState icon="bulb-outline" title="No devices yet" message="Devices you add will appear here." />;
  }
  return (
    <View className="gap-3">
      <ReconnectingNote />
      {devices.map((device) => (
        <DeviceRow key={device.id} device={device} />
      ))}
    </View>
  );
}

export function ReconnectingNote() {
  const { colors } = useTheme();
  const connected = useLive((s) => s.connected);
  if (connected) return null;
  return (
    <View className="flex-row items-center gap-2" accessibilityLiveRegion="polite">
      <ActivityIndicator size="small" color={colors.textSecondary} />
      <Text className="text-textSecondary text-sm">Reconnecting. This may be out of date.</Text>
    </View>
  );
}

function DeviceRow({ device }: { device: Device }) {
  const router = useRouter();
  const toast = useToast();
  const pending = usePendingValue(device.id, 'power');
  const on = pending ?? device.state.power ?? false;
  const status = statusText(device, pending);

  return (
    <View className={`${on ? 'bg-primary' : 'bg-surface'} rounded-2xl p-5 flex-row items-center`}>
      <Pressable
        className="flex-1"
        hitSlop={12}
        accessibilityRole="button"
        accessibilityLabel={`${device.name}, ${status}`}
        accessibilityHint="Opens its controls"
        onPress={() => router.push(`/device/${device.id}`)}
      >
        <Text className={`font-semibold text-base ${on ? 'text-white' : 'text-text'}`}>{device.name}</Text>
        <Text className={`text-xs mt-1 ${on ? 'text-white/80' : 'text-textSecondary'}`}>{status}</Text>
      </Pressable>
      <LabeledToggle
        value={on}
        label={device.name}
        onPress={() => change(device, 'power', !on, (message) => toast.error(message))}
      />
    </View>
  );
}
