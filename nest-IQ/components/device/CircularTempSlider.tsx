import { useEffect, useState } from 'react';
import { Text, View } from 'react-native';
import Svg, { Circle, G } from 'react-native-svg';
import { GestureDetector, Gesture } from 'react-native-gesture-handler';
import Animated, { runOnJS, useAnimatedProps, useSharedValue, withTiming } from 'react-native-reanimated';
import { useTheme } from '@/hooks/useTheme';

const AnimatedCircle = Animated.createAnimatedComponent(Circle);

// The ring covers three quarters of a circle and is open at the bottom.
const SWEEP = Math.PI * 1.5;
const START = Math.PI * 0.75; // bottom left, measured clockwise from the right

/** Where on the ring a touch is, from 0 to 1. In the gap it is the nearer end. */
export function ringPosition(dx: number, dy: number): number {
  'worklet';
  const turn = (Math.atan2(dy, dx) - START + Math.PI * 4) % (Math.PI * 2);
  if (turn <= SWEEP) return turn / SWEEP;
  return turn < Math.PI * 1.75 ? 1 : 0;
}

type Props = {
  size?: number;
  strokeWidth?: number;
  min?: number;
  max?: number;
  initial?: number;
  /** Set this to control the dial from outside. */
  value?: number;
  label?: string;
  onChange?: (val: number) => void;
  /** Called once, when the finger lifts. */
  onRelease?: (val: number) => void;
};

export function CircularTempSlider({
  size = 280,
  strokeWidth = 18,
  min = 16,
  max = 30,
  initial = 24,
  value,
  label = 'Target',
  onChange,
  onRelease,
}: Props) {
  const { colors } = useTheme();
  const radius = (size - strokeWidth) / 2;
  const center = size / 2;
  const circumference = 2 * Math.PI * radius;

  const [own, setOwn] = useState(Math.min(max, Math.max(min, initial)));
  const [dragged, setDragged] = useState<number | null>(null);
  const shown = dragged ?? value ?? own;
  const position = useSharedValue((shown - min) / (max - min));
  const touched = useSharedValue(shown);

  useEffect(() => {
    if (dragged === null) position.set(withTiming((shown - min) / (max - min), { duration: 150 }));
  }, [shown, dragged, min, max, position]);

  const pick = (next: number) => {
    setOwn(next);
    onChange?.(next);
  };
  const drag = (at: number) => {
    const next = Math.round(min + at * (max - min));
    setDragged(next);
    if (next !== touched.get()) pick(next);
    touched.set(next);
  };
  const release = () => {
    setDragged(null);
    onRelease?.(touched.get());
  };
  const step = (by: number) => {
    const next = Math.min(max, Math.max(min, shown + by));
    if (next === shown) return;
    pick(next);
    onRelease?.(next);
  };

  const pan = Gesture.Pan()
    .minDistance(0) // a tap on the ring works too, and the page does not scroll
    .onBegin((e) => {
      'worklet';
      position.set(ringPosition(e.x - center, e.y - center));
      runOnJS(drag)(position.get());
    })
    .onUpdate((e) => {
      'worklet';
      position.set(ringPosition(e.x - center, e.y - center));
      runOnJS(drag)(position.get());
    })
    .onFinalize(() => {
      'worklet';
      runOnJS(release)();
    });

  const animatedProps = useAnimatedProps(() => ({
    strokeDashoffset: circumference * 0.75 * (1 - position.get()),
  }));

  const ring = {
    cx: center,
    cy: center,
    r: radius,
    strokeWidth,
    fill: 'none',
    strokeDasharray: `${circumference * 0.75} ${circumference}`,
    strokeLinecap: 'round' as const,
  };

  return (
    <View
      className="items-center justify-center"
      style={{ width: size, height: size }}
      accessible
      accessibilityRole="adjustable"
      accessibilityLabel={`${label} temperature`}
      accessibilityValue={{ min, max, now: shown, text: `${shown} degrees` }}
      accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
      onAccessibilityAction={(e) => step(e.nativeEvent.actionName === 'increment' ? 1 : -1)}
    >
      <GestureDetector gesture={pan}>
        <Animated.View>
          <Svg width={size} height={size}>
            <G rotation="135" origin={`${center}, ${center}`}>
              <Circle {...ring} stroke={colors.surfaceAlt} />
              <AnimatedCircle {...ring} stroke={colors.primary} animatedProps={animatedProps} />
            </G>
          </Svg>
        </Animated.View>
      </GestureDetector>
      <View className="absolute items-center" pointerEvents="none">
        <Text className="text-text font-bold" style={{ fontSize: 72 }}>
          {shown}°
        </Text>
        <Text className="text-textSecondary text-sm">{label}</Text>
      </View>
      <View className="absolute bottom-0 flex-row justify-between" style={{ width: size * 0.56 }} pointerEvents="none">
        <Text className="text-textSecondary text-xs">{min}°</Text>
        <Text className="text-textSecondary text-xs">{max}°</Text>
      </View>
    </View>
  );
}
