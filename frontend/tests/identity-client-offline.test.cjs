// Offline only. Run with nvm Node22.22.2: node --test tests/identity-client-offline.test.cjs
// No server, socket, database, browser or external model is used.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

function harness() {
 const calls = [];
 let epoch =0;
 let tokenWrites =0;
 let token = 'synthetic-initial';
 let clears =0;
 const pending = [];
 const client = {
 interceptors: { request: { use() {} }, response: { use() {} } },
 };
 for (const method of ['get', 'post', 'put', 'delete']) {
 client[method] = (...args) => {
 calls.push({ method, url: args[0], config: args[2] });
 return new Promise((resolve, reject) => pending.push({ resolve, reject }));
 };
 }
 const auth = {
 getAdminSessionEpoch: () => epoch,
 getAdminToken: () => token,
 setAdminToken: () => { tokenWrites +=1; epoch +=1; },
 syncPreferredAdminHome() {},
 clearAdminSession: () => { clears +=1; token = null; epoch +=1; },
 };
 const axios = { create: () => client, isAxiosError: value => value?.isAxiosError === true };
 const source = fs.readFileSync(path.join(__dirname, '../src/services/adminService.ts'), 'utf8');
 const output = ts.transpileModule(source, {
 compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
 }).outputText;
 const exports = {};
 new Function('require', 'exports', output)(id => {
 if (id === 'axios') return { default: axios };
 if (id === '../utils/adminAuth') return auth;
 if (id === '../utils/apiBase') return { API_BASE_URL: '/synthetic' };
 throw new Error('Unexpected dependency');
 }, exports);
 return {
 api: exports, calls, pending,
 tokenWrites: () => tokenWrites,
 token: () => token, clears: () => clears,
 switchIdentity: () => { token = 'synthetic-B'; epoch +=1; },
 success(index, data) { pending[index].resolve({ data: { code:200, message:'ok', data, timestamp:'2030-01-01T00:00:00Z' } }); },
 fail(index, status, category) {
 pending[index].reject({ isAxiosError:true, config:{ data:'PRIVATE_PASSWORD', headers:{ Authorization:'PRIVATE_TOKEN' } },
 response:{ status, data:{ message:'PRIVATE_RESPONSE', data:{ error_code:category, secret:'PRIVATE_SECRET' }, trace_id:'offline-040' } } });
 },
 };
}

const user = { id:7, username:'alice', email:'alice@example.test', is_active:true,
 created_at:'2029-01-01T00:00:00Z', login_count:1, full_name:null, phone:null, preferred_home_path:'' };

test('login failures classify nested data.error_code without copying secrets or writing tokens', async () => {
 for (const [status, category] of [[400,'INVALID_BODY'], [401,'INVALID_CREDENTIALS'], [503,'TOKEN_ISSUE_FAILED']]) {
 const h = harness();
 const request = h.api.authApi.login({ username:'alice@example.test', password:'synthetic-only' });
 h.fail(0, status, category);
 await assert.rejects(request, error => {
 assert.equal(error.error_code, category);
 assert.equal(error.code, status);
 assert.equal(error.trace_id, 'offline-040');
 assert.doesNotMatch(JSON.stringify(error), /PRIVATE_/);
 return true;
 });
 assert.equal(h.tokenWrites(),0);
 }
});

test('late login success cannot establish a token after identity change or caller disposal', async () => {
 for (const dispose of [false,true]) {
 const h = harness();
 let active = true;
 const request = h.api.authApi.login({ username:'alice@example.test', password:'synthetic-only' }, () => active);
 if (dispose) active = false; else h.switchIdentity();
 h.success(0, { token:'synthetic-token', expires_in:86400, user });
 await assert.rejects(request);
 assert.equal(h.tokenWrites(),0);
 }
});

test('superseded login cannot overwrite the newer successful attempt', async () => {
 const h = harness();
 const first = h.api.authApi.login({ username:'alice@example.test', password:'synthetic-only' });
 const second = h.api.authApi.login({ username:'alice@example.test', password:'synthetic-only' });
 h.success(1, { token:'synthetic-new', expires_in:86400, user });
 await second;
 h.success(0, { token:'synthetic-old', expires_in:86400, user });
 await assert.rejects(first);
 assert.equal(h.tokenWrites(),1);
});

test('profile accepts nullable optional fields and empty home but rejects missing DTO', async () => {
 const h = harness();
 const valid = h.api.profileApi.getProfile();
 h.success(0, user);
 assert.deepEqual(await valid, user);
 const invalid = h.api.profileApi.getProfile();
 h.success(1, null);
 await assert.rejects(invalid);
 const recovery = h.api.profileApi.getProfile();
 h.success(2, user);
 assert.deepEqual(await recovery, user);
 assert.equal(h.calls.length,3);
});

test('roles users and bindings refresh always issue a new GET, including valid empty arrays', async () => {
 const h = harness();
 const reads = [() => h.api.rbacApi.getRoles(), () => h.api.usersApi.getUsers(), () => h.api.rbacApi.getBindings({ user_id:7 })];
 for (const read of reads) {
 for (let attempt =0; attempt <2; attempt +=1) {
 const index = h.calls.length;
 const request = read();
 h.success(index, index <2 || index >=4 ? [] : { items:[], total:0, total_pages:0 });
 await request;
 }
 }
 assert.equal(h.calls.length,6);
 assert.ok(h.calls.every(call => call.method === 'get'));
});


test('login public method exists and successful current attempt writes exactly one token', async () => {
 const h = harness();
 assert.equal(typeof h.api.authApi.login, 'function');
 const request = h.api.authApi.login({ username:'alice@example.test', password:'synthetic-only' });
 h.success(0, { token:'synthetic-token', expires_in:86400, user });
 await request;
 assert.equal(h.tokenWrites(),1);
});

test('scope-specific missing and whitespace IDs reject before POST without changing global scope', async () => {
 for (const [scope_type, field, label] of [['tenant','tenant_id','Tenant ID'], ['project','project_id','Project ID'], ['kb','kb_id','Knowledge Base ID']]) {
 for (const value of [undefined,'',' ']) {
 const h = harness();
 const payload = { user_id:7, role_name:'viewer', scope_type, [field]:value };
 assert.ok(h.api.bindingScopeError(payload).includes(label));
 await assert.rejects(h.api.rbacApi.createBinding(payload));
 assert.equal(h.calls.length,0);
 }
 }
 const h = harness();
 const request = h.api.rbacApi.createBinding({ user_id:7, role_name:'viewer', scope_type:'global' });
 assert.equal(h.calls.length,1);
 h.success(0, { id:9 });
 await request;
});

const binding = { id:9, user_id:7, username:null, email:null, role_id:2, role_name:'viewer', scope_type:'global',
 tenant_id:null, project_id:null, kb_id:null, expires_at:null, created_by:null, created_at:'2029-01-01T00:00:00Z' };

test('binding reads reject every missing required field and wrong nullable type then recover', async () => {
 for (const field of Object.keys(binding)) {
 const h = harness();
 const invalid = { ...binding };
 delete invalid[field];
 const request = h.api.rbacApi.getBindings({ user_id:7 });
 h.success(0, [invalid]);
 await assert.rejects(request);
 const recovery = h.api.rbacApi.getBindings({ user_id:7 });
 h.success(1, [binding]);
 assert.deepEqual(await recovery, [binding]);
 }
 for (const field of ['username','email','tenant_id','project_id','kb_id','expires_at','created_by']) {
 const h = harness();
 const request = h.api.rbacApi.getBindings({ user_id:7 });
 h.success(0, [{ ...binding, [field]:false }]);
 await assert.rejects(request);
 }
});


function sessionHarness() {
 let token = 'synthetic-A';
 let epoch =1;
 let clears =0;
 const pending = [];
 const auth = { getCurrentUser: () => new Promise((resolve, reject) => pending.push({ resolve, reject })), logout: async () => {} };
 const output = ts.transpileModule(fs.readFileSync(path.join(__dirname, '../src/services/adminSession.ts'), 'utf8'), {
 compilerOptions: { module:ts.ModuleKind.CommonJS, target:ts.ScriptTarget.ES2022 },
 }).outputText;
 const exports = {};
 new Function('require', 'exports', output)(id => {
 if (id === './adminService') return { authApi:auth };
 if (id === '../utils/adminAuth') return {
 getAdminToken: () => token, getAdminSessionEpoch: () => epoch,
 clearAdminSession: () => { clears +=1; token = null; epoch +=1; }, syncPreferredAdminHome() {},
 };
 throw new Error('Unexpected dependency');
 }, exports);
 return { api:exports, pending, clears:() => clears,
 switchIdentity: () => { token = 'synthetic-B'; epoch +=1; } };
}

test('session verification separates identities and old rejection/finally cannot clear or detach new verification', async () => {
 const h = sessionHarness();
 const first = h.api.verifyAdminSession();
 h.switchIdentity();
 const second = h.api.verifyAdminSession();
 assert.equal(h.pending.length,2);
 h.pending[0].reject(new Error('synthetic old identity rejection'));
 assert.equal(await first,false);
 assert.equal(h.clears(),0);
 const sameB = h.api.verifyAdminSession();
 assert.equal(h.pending.length,2);
 h.pending[1].resolve(user);
 assert.equal(await second,true);
 assert.equal(await sameB,true);
 assert.equal(h.clears(),0);
});

test('late successful verification of old identity is not published and cannot clear new identity', async () => {
 const h = sessionHarness();
 const first = h.api.verifyAdminSession();
 h.switchIdentity();
 const second = h.api.verifyAdminSession();
 h.pending[0].resolve(user);
 assert.equal(await first,false);
 assert.equal(h.clears(),0);
 h.pending[1].resolve(user);
 assert.equal(await second,true);
});


test('logout clears locally before audit completion and its captured header never uses new identity', async () => {
 for (const failed of [false,true]) {
 const h = harness();
 const request = h.api.authApi.logout();
 assert.equal(h.token(),null);
 assert.equal(h.clears(),1);
 assert.equal(h.calls[0].config.headers.Authorization,'Bearer synthetic-initial');
 h.switchIdentity();
 if (failed) h.fail(0,401,'INVALID_TOKEN'); else h.success(0,null);
 await request;
 assert.equal(h.token(),'synthetic-B');
 assert.equal(h.clears(),1);
 }
});
