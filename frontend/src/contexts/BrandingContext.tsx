import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { fetchPublicBranding } from '../services/brandingService';
import {
  buildBrandingCssVars,
  DEFAULT_BRANDING,
  resolveBrandAssetUrl,
  type PublicBrandingConfig,
} from '../services/brandingUtils';

interface BrandingContextValue {
  branding: PublicBrandingConfig;
  refreshBranding: () => Promise<void>;
}

const BrandingContext = createContext<BrandingContextValue>({
  branding: DEFAULT_BRANDING,
  refreshBranding: async () => {},
});

export function BrandingProvider({ children }: { children: ReactNode }) {
  const [branding, setBranding] = useState<PublicBrandingConfig>(DEFAULT_BRANDING);

  const applyDocumentBranding = useCallback((cfg: PublicBrandingConfig) => {
    if (typeof document === 'undefined') return;
    if (cfg.browser_title) {
      document.title = cfg.browser_title;
    }
    const vars = buildBrandingCssVars(cfg);
    for (const [k, v] of Object.entries(vars)) {
      document.documentElement.style.setProperty(k, v);
    }
    const faviconHref = resolveBrandAssetUrl(cfg.favicon_url, '/icon.png');
    let linkEl = document.querySelector("link[rel~='icon']") as HTMLLinkElement | null;
    if (!linkEl) {
      linkEl = document.createElement('link');
      linkEl.rel = 'icon';
      document.head.appendChild(linkEl);
    }
    linkEl.href = faviconHref;
  }, []);

  const refreshBranding = useCallback(async () => {
    try {
      const loaded = await fetchPublicBranding();
      setBranding(loaded);
      applyDocumentBranding(loaded);
    } catch {
      applyDocumentBranding(DEFAULT_BRANDING);
    }
  }, [applyDocumentBranding]);

  useEffect(() => {
    void refreshBranding();
  }, [refreshBranding]);

  const value = useMemo(() => ({ branding, refreshBranding }), [branding, refreshBranding]);
  return <BrandingContext.Provider value={value}>{children}</BrandingContext.Provider>;
}

export function useBranding(): BrandingContextValue {
  return useContext(BrandingContext);
}
