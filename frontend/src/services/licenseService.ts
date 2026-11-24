import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type { EffectiveLicenseInfo, LicenseUsageCounters } from './licenseUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Strictly unscoped global admin client (Bearer token only).
export const licenseAdminApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

licenseAdminApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

licenseAdminApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    const status = error.response?.status;
    if (status === 401 && error.config) {
      const epoch = requestEpochs.get(error.config);
      const token = requestTokens.get(error.config);
      if (epoch === getAdminSessionEpoch() && token === getAdminToken()) {
        clearAdminSession();
      }
    }
    return Promise.reject(error);
  }
);

export async function fetchAdminLicense(): Promise<{ license: EffectiveLicenseInfo; usage: LicenseUsageCounters }> {
  const res = await licenseAdminApiClient.get<ApiEnvelope<{ license: EffectiveLicenseInfo; usage: LicenseUsageCounters }>>(
    '/api/v1/admin/license'
  );
  return res.data.data;
}

export async function verifyPreviewLicense(token: string): Promise<EffectiveLicenseInfo> {
  const res = await licenseAdminApiClient.post<ApiEnvelope<{ preview: EffectiveLicenseInfo }>>(
    '/api/v1/admin/license/verify-preview',
    { token }
  );
  return res.data.data.preview;
}

export async function activateAdminLicense(token: string): Promise<{ license: EffectiveLicenseInfo; usage: LicenseUsageCounters }> {
  const res = await licenseAdminApiClient.post<ApiEnvelope<{ license: EffectiveLicenseInfo; usage: LicenseUsageCounters }>>(
    '/api/v1/admin/license/activate',
    { token }
  );
  return res.data.data;
}

export async function resetAdminLicense(): Promise<EffectiveLicenseInfo> {
  const res = await licenseAdminApiClient.delete<ApiEnvelope<{ license: EffectiveLicenseInfo }>>('/api/v1/admin/license');
  return res.data.data.license;
}
