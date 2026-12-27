import { fireEvent, render, screen } from '@testing-library/react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { ApiError } from '@/src/lib/api';
import { signIn, signUp, useSession } from '@/src/lib/session';
import { SignInScreen } from './SignInScreen';
import { SignUpScreen } from './SignUpScreen';

const mockRouter = { replace: jest.fn(), back: jest.fn(), canGoBack: () => true };
jest.mock('expo-router', () => ({ useRouter: () => mockRouter }));
jest.mock('@/src/lib/session', () => ({
  signIn: jest.fn(),
  signUp: jest.fn(),
  useSession: jest.fn(),
}));
const type = (label: string, value: string) => fireEvent.changeText(screen.getByLabelText(label), value);
const press = (name: string) => fireEvent.press(screen.getByRole('button', { name }));

let ended: 'expired' | null;
beforeEach(() => {
  jest.clearAllMocks();
  ended = null;
  jest.mocked(useSession).mockImplementation(((pick: (s: object) => unknown) => pick({ ended })) as never);
});

describe('sign in', () => {
  it('sends the email without the spaces a keyboard adds', async () => {
    await render(<SignInScreen />);
    await type('Email', ' Dan@example.com ');
    await type('Password', ' secret with spaces ');
    await press('Sign In');
    expect(signIn).toHaveBeenCalledWith('Dan@example.com', ' secret with spaces ');
  });

  it('explains missing and wrong input without calling the server', async () => {
    await render(<SignInScreen />);
    await press('Sign In');
    expect(screen.getByText('Enter your email.')).toBeTruthy();
    expect(screen.getByText('Enter your password.')).toBeTruthy();
    await type('Email', 'dan@');
    expect(screen.getByText('Enter a valid email, like you@example.com.')).toBeTruthy();
    expect(signIn).not.toHaveBeenCalled();
  });

  it('shows the server message and allows another try', async () => {
    jest.mocked(signIn).mockRejectedValueOnce(new ApiError('invalid_credentials', 'Wrong email or password.', 401));
    await render(<SignInScreen />);
    await type('Email', 'dan@example.com');
    await type('Password', 'nope');
    await press('Sign In');
    expect(screen.getByText('Wrong email or password.')).toBeTruthy();
    await press('Sign In');
    expect(signIn).toHaveBeenCalledTimes(2);
  });

  it('says why someone is asked to sign in again', async () => {
    ended = 'expired';
    await render(<SignInScreen />);
    expect(screen.getByText('Please sign in again to continue.')).toBeTruthy();
  });
});

describe('sign up', () => {
  async function fill() {
    await render(
      <SafeAreaProvider
        initialMetrics={{ frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 47, left: 0, right: 0, bottom: 34 } }}
      >
        <SignUpScreen />
      </SafeAreaProvider>,
    );
    await type('Full Name', 'Dan');
    await type('Email', 'dan@example.com');
    await type('Password', 'correct horse');
  }

  it('needs the terms to be accepted', async () => {
    await fill();
    await press('Sign Up');
    expect(screen.getByText('Accept the terms to continue.')).toBeTruthy();
    expect(signUp).not.toHaveBeenCalled();
  });

  it('congratulates first, then opens the app', async () => {
    const enter = jest.fn();
    jest.mocked(signUp).mockResolvedValue(enter);
    await fill();
    await fireEvent.press(screen.getByRole('checkbox'));
    await press('Sign Up');
    expect(await screen.findByText('Congratulations!')).toBeTruthy();
    expect(enter).not.toHaveBeenCalled();
    await press('Get Started');
    expect(enter).toHaveBeenCalled();
  });

  it('puts a taken email under the email input', async () => {
    jest.mocked(signUp).mockRejectedValue(new ApiError('email_taken', 'An account already uses this email.', 409));
    await fill();
    await fireEvent.press(screen.getByRole('checkbox'));
    await press('Sign Up');
    expect(screen.getByText('An account already uses this email.')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
