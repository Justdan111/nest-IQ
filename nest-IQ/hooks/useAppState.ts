import {
  createContext,
  createElement,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { useSession } from '@/src/lib/session';
import type { User } from '@/types';

// Sample values until the API has these (Phase 2). The name and email are real.
const SAMPLE = {
  homeName: 'Fillo House',
  address: 'Sylhet, Bangladesh',
};

type AppStateContextValue = {
  user: User;
  setUser: (u: User) => void;
  awayMode: boolean;
  setAwayMode: (b: boolean) => void;
};

const AppStateContext = createContext<AppStateContextValue | null>(null);

export function AppStateProvider({ children }: { children: ReactNode }) {
  const account = useSession((s) => s.user);
  // Profile edits stay on this phone until the API can save them.
  const [edited, setUser] = useState<User | null>(null);
  const user = useMemo<User>(
    () => (edited && edited.id === account?.id ? edited : { ...SAMPLE, id: '', name: '', email: '', ...account }),
    [edited, account],
  );
  const [awayMode, setAwayMode] = useState(false);

  const value = useMemo<AppStateContextValue>(
    () => ({ user, setUser, awayMode, setAwayMode }),
    [user, awayMode],
  );

  return createElement(AppStateContext.Provider, { value }, children);
}

export function useAppState() {
  const ctx = useContext(AppStateContext);
  if (!ctx) throw new Error('useAppState must be used within an AppStateProvider');
  return ctx;
}
