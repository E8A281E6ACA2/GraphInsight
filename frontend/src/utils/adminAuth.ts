import { useSyncExternalStore } from 'react';

const ADMIN_TOKEN_KEY = 'admin_token';
let sessionEpoch =0;
let observedToken: string | null = null;

// An opaque client generation, not a server session/revocation mechanism.
export function getAdminSessionEpoch(): number {
 const token = getAdminToken();
 if (token !== observedToken) {
 observedToken = token;
 sessionEpoch +=1;
 }
 return sessionEpoch;
}

export function useAdminSessionEpoch(): number {
 return useSyncExternalStore(subscribeAdminSessionChange, getAdminSessionEpoch, () =>0);
}
const ADMIN_HOME_KEY = 'admin_home_path';
const ADMIN_SESSION_EVENT = 'graphinsight:admin-session-change';

export type AdminHomePath = '/admin/dashboard' | '/workspace';

type AdminSessionChangeDetail = {
  authenticated: boolean;
};

function emitAdminSessionChange(detail: AdminSessionChangeDetail): void {
  if (typeof window === 'undefined') {
    return;
  }
  observedToken = getAdminToken();
 sessionEpoch +=1;
 window.dispatchEvent(new CustomEvent<AdminSessionChangeDetail>(ADMIN_SESSION_EVENT, { detail }));
}

export function getAdminToken(): string | null {
  if (typeof window === 'undefined') {
    return null;
  }
  return window.localStorage.getItem(ADMIN_TOKEN_KEY);
}

export function hasAdminToken(): boolean {
  return Boolean(getAdminToken());
}

export function setAdminToken(token: string): void {
  if (typeof window === 'undefined') {
    return;
  }
  window.localStorage.setItem(ADMIN_TOKEN_KEY, token);
  emitAdminSessionChange({ authenticated: true });
}

export function clearAdminSession(): void {
  if (typeof window === 'undefined') {
    return;
  }
  window.localStorage.removeItem(ADMIN_TOKEN_KEY);
  emitAdminSessionChange({ authenticated: false });
}

export function subscribeAdminSessionChange(listener: (authenticated: boolean) => void): () => void {
  if (typeof window === 'undefined') {
    return () => {};
  }

  const handler = (event: Event) => {
    const customEvent = event as CustomEvent<AdminSessionChangeDetail>;
    listener(Boolean(customEvent.detail?.authenticated));
  };

  const storageHandler = (event: StorageEvent) => {
 if (event.key === ADMIN_TOKEN_KEY || event.key === null) {
 getAdminSessionEpoch();
 listener(hasAdminToken());
 }
 };
 window.addEventListener('storage', storageHandler);
 window.addEventListener(ADMIN_SESSION_EVENT, handler as EventListener);
  return () => {
    window.removeEventListener(ADMIN_SESSION_EVENT, handler as EventListener);
 window.removeEventListener('storage', storageHandler);
  };
}

export function getPreferredAdminHome(): AdminHomePath {
  if (typeof window === 'undefined') {
    return '/admin/dashboard';
  }
  const value = window.localStorage.getItem(ADMIN_HOME_KEY);
  return value === '/workspace' ? '/workspace' : '/admin/dashboard';
}

export function setPreferredAdminHome(path: AdminHomePath): void {
  if (typeof window === 'undefined') {
    return;
  }
  window.localStorage.setItem(ADMIN_HOME_KEY, path);
}

export function syncPreferredAdminHome(path?: string | null): void {
  if (path === '/workspace' || path === '/admin/dashboard') {
    setPreferredAdminHome(path);
  }
}
