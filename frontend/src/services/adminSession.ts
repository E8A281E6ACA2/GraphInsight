import { authApi } from './adminService';
import { clearAdminSession, getAdminToken, getAdminSessionEpoch, syncPreferredAdminHome } from '../utils/adminAuth';

const SESSION_CACHE_TTL_MS =5000;
const SESSION_VERIFY_TIMEOUT_MS =8000;

type Verification = { token: string; epoch: number; generation: number; promise: Promise<boolean> };
let inflight: Verification | null = null;
let generation =0;
let cached: { token: string; epoch: number; verifiedAt: number } | null = null;

export async function verifyAdminSession(): Promise<boolean> {
 const token = getAdminToken();
 const epoch = getAdminSessionEpoch();
 if (!token) {
 generation +=1;
 cached = null;
 inflight = null;
 return false;
 }
 if (cached?.token === token && cached.epoch === epoch && Date.now() - cached.verifiedAt < SESSION_CACHE_TTL_MS) return true;
 if (inflight?.token === token && inflight.epoch === epoch) return inflight.promise;

 const id = ++generation;
 const current = () => id === generation && token === getAdminToken() && epoch === getAdminSessionEpoch();
 const promise = (async () => {
 let timer: ReturnType<typeof setTimeout> | undefined;
 try {
 const timeout = new Promise<never>((_, reject) => {
 timer = setTimeout(() => reject(new Error('SESSION_VERIFY_TIMEOUT')), SESSION_VERIFY_TIMEOUT_MS);
 });
 const user = await Promise.race([authApi.getCurrentUser(), timeout]);
 if (!current()) return false;
 syncPreferredAdminHome(user?.preferred_home_path);
 cached = { token, epoch, verifiedAt: Date.now() };
 return true;
 } catch {
 if (current()) {
 cached = null;
 clearAdminSession();
 }
 return false;
 } finally {
 if (timer !== undefined) clearTimeout(timer);
 if (inflight?.generation === id) inflight = null;
 }
 })();
 inflight = { token, epoch, generation: id, promise };
 return promise;
}

export async function logoutAdminSession(): Promise<void> {
 const token = getAdminToken();
 const epoch = getAdminSessionEpoch();
 generation +=1;
 inflight = null;
 cached = null;
 try {
 await authApi.logout();
 } catch {
 if (token === getAdminToken() && epoch === getAdminSessionEpoch()) clearAdminSession();
 }
}
