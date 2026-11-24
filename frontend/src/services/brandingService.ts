import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import {
  mergePublicBranding,
  type AdminBrandingRecord,
  type PublicBrandingConfig,
} from './brandingUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Strictly unscoped global admin client (Bearer token only).
export const brandingAdminApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

brandingAdminApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

brandingAdminApiClient.interceptors.response.use(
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

export async function fetchPublicBranding(): Promise<PublicBrandingConfig> {
  const res = await axios.get<ApiEnvelope<Partial<PublicBrandingConfig>>>(`${API_BASE_URL}/api/v1/public/branding`, {
    timeout: 10000,
  });
  return mergePublicBranding(res.data?.data);
}

export async function fetchAdminBranding(): Promise<{
  branding: AdminBrandingRecord;
  white_label_licensed: boolean;
  license_edition: string;
  license_status: string;
}> {
  const res = await brandingAdminApiClient.get<
    ApiEnvelope<{
      branding: AdminBrandingRecord;
      white_label_licensed: boolean;
      license_edition: string;
      license_status: string;
    }>
  >('/api/v1/admin/branding');
  return res.data.data;
}

export async function updateAdminBranding(payload: {
  brand_name: string;
  brand_subtitle: string;
  browser_title: string;
  login_heading: string;
  login_subheading: string;
  footer_copyright: string;
  hide_powered_by: boolean;
  primary_color: string;
  accent_color: string;
}): Promise<AdminBrandingRecord> {
  const res = await brandingAdminApiClient.put<ApiEnvelope<{ branding: AdminBrandingRecord }>>(
    '/api/v1/admin/branding',
    payload
  );
  return res.data.data.branding;
}

export async function uploadAdminBrandAsset(
  slot: 'logo' | 'favicon' | 'login_hero',
  payload: { mime_type: string; content_base64: string }
): Promise<AdminBrandingRecord> {
  const res = await brandingAdminApiClient.post<ApiEnvelope<{ branding: AdminBrandingRecord }>>(
    `/api/v1/admin/branding/assets/${slot}`,
    payload
  );
  return res.data.data.branding;
}

export async function resetAdminBranding(): Promise<AdminBrandingRecord> {
  const res = await brandingAdminApiClient.delete<ApiEnvelope<{ branding: AdminBrandingRecord }>>(
    '/api/v1/admin/branding'
  );
  return res.data.data.branding;
}
