import { Modal, Pressable, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import Animated, { SlideInDown, SlideOutDown } from 'react-native-reanimated';

type Props = {
  visible: boolean;
  onClose: () => void;
  children: React.ReactNode;
};

export function BottomSheet({ visible, onClose, children }: Props) {
  const insets = useSafeAreaInsets();
  return (
    <Modal
      visible={visible}
      transparent
      animationType="fade"
      onRequestClose={onClose}
      statusBarTranslucent
    >
      {/* The backdrop is behind the sheet, not around it: iOS hides everything
          inside a pressable from screen readers. */}
      <View className="flex-1 justify-end" accessibilityViewIsModal>
        <Pressable
          className="absolute inset-0 bg-black/60"
          onPress={onClose}
          accessibilityRole="button"
          accessibilityLabel="Close"
        />
        <Animated.View
          entering={SlideInDown.duration(300)}
          exiting={SlideOutDown.duration(200)}
          className="bg-surface rounded-t-3xl px-5 pt-4"
          // Must be known before the slide starts. A SafeAreaView adds its
          // padding later, which pushed the bottom of the sheet off screen.
          style={{ paddingBottom: insets.bottom + 32 }}
        >
          <View className="items-center mb-3">
            <View className="w-10 h-1 rounded-full bg-border" />
          </View>
          {children}
        </Animated.View>
      </View>
    </Modal>
  );
}
