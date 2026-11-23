export type LocaleCode = 'zh-CN' | 'en-US';

export const LOCALE_STORAGE_KEY = 'gi_locale';

/**
 * Pure locale resolver with zero React/MUI imports for offline Node tests.
 */
export function resolveInitialLocale(storageValue?: string | null): LocaleCode {
  if (typeof storageValue !== 'string') {
    return 'zh-CN';
  }
  const normalized = storageValue.trim().toLowerCase();
  if (normalized === 'en' || normalized === 'en-us' || normalized.startsWith('en-')) {
    return 'en-US';
  }
  if (normalized === 'zh' || normalized === 'zh-cn' || normalized.startsWith('zh-')) {
    return 'zh-CN';
  }
  return 'zh-CN';
}

export function toggleLocaleCode(current: LocaleCode): LocaleCode {
  return current === 'zh-CN' ? 'en-US' : 'zh-CN';
}
