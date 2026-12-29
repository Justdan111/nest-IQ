require('react-native-reanimated').setUpTests();
require('react-native-gesture-handler/jestSetup');
// Connects two native libraries. There is nothing native to connect in tests.
jest.mock('react-native-gesture-handler/lib/module/handlers/gestures/installUIRuntimeBindings', () => ({
  installUIRuntimeBindings: () => {},
}));
