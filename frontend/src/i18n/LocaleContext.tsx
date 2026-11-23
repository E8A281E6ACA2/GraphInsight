import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { translateMessage } from './dictionaries';
import type { I18nKey } from './dictionaries';
import { LOCALE_STORAGE_KEY, resolveInitialLocale, toggleLocaleCode } from './localeUtils';
import type { LocaleCode } from './localeUtils';

type LocaleContextValue = {
  locale: LocaleCode;
  setLocale: (next: LocaleCode) => void;
  toggleLocale: () => void;
  t: (key: I18nKey) => string;
};

const LocaleContext = createContext<LocaleContextValue | null>(null);

function readStoredLocale(): LocaleCode {
  if (typeof window === 'undefined') {
    return 'zh-CN';
  }
  try {
    return resolveInitialLocale(window.localStorage.getItem(LOCALE_STORAGE_KEY));
  } catch {
    return 'zh-CN';
  }
}

export const LocaleProvider: React.FC<{ children: ReactNode }> = ({ children }) => {
  const [locale, setLocaleState] = useState<LocaleCode>(readStoredLocale);

  const setLocale = useCallback((next: LocaleCode) => {
    setLocaleState(next);
    if (typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(LOCALE_STORAGE_KEY, next);
      } catch {
        // Ignore storage quota / private mode failures.
      }
    }
  }, []);

  const toggleLocale = useCallback(() => {
    setLocale(toggleLocaleCode(locale));
  }, [locale, setLocale]);

  useEffect(() => {
    if (typeof document !== 'undefined') {
      document.documentElement.lang = locale;
    }
  }, [locale]);

  const t = useCallback((key: I18nKey) => translateMessage(locale, key), [locale]);

  const value = useMemo(
    () => ({
      locale,
      setLocale,
      toggleLocale,
      t,
    }),
    [locale, setLocale, toggleLocale, t]
  );

  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
};

export function useI18n(): LocaleContextValue {
  const ctx = useContext(LocaleContext);
  if (!ctx) {
    return {
      locale: 'zh-CN',
      setLocale: () => {},
      toggleLocale: () => {},
      t: (key: I18nKey) => translateMessage('zh-CN', key),
    };
  }
  return ctx;
}
