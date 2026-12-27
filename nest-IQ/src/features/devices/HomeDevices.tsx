import { ActivityIndicator, Text, View } from 'react-native';
import { EmptyState } from '@/components/ui/EmptyState';
import { LabeledToggle } from '@/components/ui/DeviceToggleRow';
import { useToast } from '@/components/ui/Toast';
import { useTheme } from '@/hooks/useTheme';
import { useDevices, type Device } from './devices';
import { useLive } from './live';
import { setPower, usePendingPower } from './power';

/** The real devices in the home, with live state. */
export function HomeDevices() {
  const { colors } = useTheme();
  const { data: devices, error, isFetching, refetch } = useDevices();
  const connected = useLive((s) => s.connected);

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
      {connected ? null : (
        <View className="flex-row items-center gap-2" accessibilityLiveRegion="polite">
          <ActivityIndicator size="small" color={colors.textSecondary} />
          <Text className="text-textSecondary text-sm">Reconnecting. This may be out of date.</Text>
        </View>
      )}
      {devices.map((device) => (
        <DeviceRow key={device.id} device={device} />
      ))}
    </View>
  );
}

function DeviceRow({ device }: { device: Device }) {
  const toast = useToast();
  const pending = usePendingPower((s) => s[device.id]);
  const on = pending ?? device.state.power ?? false;

  let status = on ? 'On' : 'Off';
  if (pending !== undefined) status = pending ? 'Turning on…' : 'Turning off…';
  // Offline is about reaching the device, not about whether it is on.
  else if (!device.online) status = `Offline · last seen ${on ? 'on' : 'off'}`;

  return (
    <View className={`${on ? 'bg-primary' : 'bg-surface'} rounded-2xl p-5 flex-row items-center`}>
      <View className="flex-1">
        <Text className={`font-semibold text-base ${on ? 'text-white' : 'text-text'}`}>{device.name}</Text>
        <Text className={`text-xs mt-1 ${on ? 'text-white/80' : 'text-textSecondary'}`}>{status}</Text>
      </View>
      <LabeledToggle
        value={on}
        label={device.name}
        onPress={() => setPower(device, !on, (message) => toast.error(message))}
      />
    </View>
  );
}
