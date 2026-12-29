import { useState } from 'react';
import { View } from 'react-native';
import { Gesture, GestureDetector } from 'react-native-gesture-handler';
import Animated, {
  runOnJS,
  useAnimatedStyle,
  useDerivedValue,
  useSharedValue,
  withTiming,
} from 'react-native-reanimated';
import { useTheme } from '@/hooks/useTheme';

const TRACK_HEIGHT = 6;
const THUMB_SIZE = 22;

type Props = {
  value: number;
  onChange: (value: number) => void;
  /** Called once, when the finger lifts. */
  onRelease?: (value: number) => void;
  /** What it adjusts, for screen readers. */
  label?: string;
  min?: number;
  max?: number;
};

/**
 * Custom 0–100 slider used by the Light control screen's intensity row. Built
 * on Reanimated + gesture-handler to avoid pulling in another dependency.
 */
export function IntensitySlider({ value, onChange, onRelease, label = 'Intensity', min = 0, max = 100 }: Props) {
  const { colors } = useTheme();
  const [trackWidth, setTrackWidth] = useState(0);
  const offset = useSharedValue(0);
  const start = useSharedValue(0);

  const clampOffset = (next: number) => {
    'worklet';
    const usable = Math.max(0, trackWidth - THUMB_SIZE);
    return Math.min(usable, Math.max(0, next));
  };

  // Keep the thumb in sync with externally-controlled value.
  useDerivedValue(() => {
    const usable = Math.max(0, trackWidth - THUMB_SIZE);
    const pct = (value - min) / (max - min);
    offset.value = withTiming(clampOffset(pct * usable), { duration: 80 });
  });

  const valueAt = (at: number) => {
    const usable = Math.max(1, trackWidth - THUMB_SIZE);
    return Math.round(min + (at / usable) * (max - min));
  };
  const reportValue = (at: number) => onChange(valueAt(at));
  const reportRelease = (at: number) => onRelease?.(valueAt(at));
  const step = (by: number) => {
    const next = Math.min(max, Math.max(min, value + by));
    onChange(next);
    onRelease?.(next);
  };

  const pan = Gesture.Pan()
    .hitSlop(12) // 22 wide plus 12 on both sides is over the 44 point minimum
    .onBegin(() => {
      start.set(offset.get());
    })
    .onUpdate((e) => {
      const next = clampOffset(start.value + e.translationX);
      offset.set(next);
      runOnJS(reportValue)(next);
    })
    .onEnd(() => {
      runOnJS(reportRelease)(offset.get());
    });

  const fillStyle = useAnimatedStyle(() => ({
    width: offset.value + THUMB_SIZE / 2,
  }));
  const thumbStyle = useAnimatedStyle(() => ({
    transform: [{ translateX: offset.value }],
  }));

  return (
    <View
      onLayout={(e) => setTrackWidth(e.nativeEvent.layout.width)}
      style={{ height: THUMB_SIZE + 8, justifyContent: 'center' }}
      accessible
      accessibilityRole="adjustable"
      accessibilityLabel={label}
      accessibilityValue={{ min, max, now: value, text: `${value}%` }}
      accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
      onAccessibilityAction={(e) => step(e.nativeEvent.actionName === 'increment' ? 10 : -10)}
    >
      <View
        style={{
          position: 'absolute',
          left: 0,
          right: 0,
          height: TRACK_HEIGHT,
          borderRadius: TRACK_HEIGHT / 2,
          backgroundColor: colors.surfaceAlt,
        }}
      />
      <Animated.View
        style={[
          {
            position: 'absolute',
            left: 0,
            height: TRACK_HEIGHT,
            borderRadius: TRACK_HEIGHT / 2,
            backgroundColor: colors.primary,
          },
          fillStyle,
        ]}
      />
      <GestureDetector gesture={pan}>
        <Animated.View
          style={[
            {
              width: THUMB_SIZE,
              height: THUMB_SIZE,
              borderRadius: THUMB_SIZE / 2,
              backgroundColor: colors.primary,
              borderWidth: 3,
              borderColor: '#FFFFFF',
            },
            thumbStyle,
          ]}
        />
      </GestureDetector>
    </View>
  );
}
