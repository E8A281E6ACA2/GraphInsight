import { expect, test, type BrowserContext, type Page, type Request } from '@playwright/test';

const userAEmail = 'admin_a@example.invalid';
const userBEmail = 'admin_b@example.invalid';
const userAPassword = process.env.E2E_USER_A_PASSWORD || '';
const userBPassword = process.env.E2E_USER_B_PASSWORD || '';

function assertPasswordsPresent() {
  if (!userAPassword || !userBPassword) {
    throw new Error('E2E_USER_A_PASSWORD and E2E_USER_B_PASSWORD are required');
  }
}

function getSectionControls(page: Page) {
  const section = page.locator('#retrieval-mode-independent-cas');
  return {
    section,
    modeSelect: section.getByLabel('检索模式'),
    refreshButton: section.getByRole('button', { name: '刷新' }),
    discardButton: section.getByRole('button', { name: '丢弃本键草稿' }),
    saveButton: section.getByRole('button', { name: '保存检索模式' }),
  };
}

test.describe.serial('GI-WO-040.01 + GI-WO-070.01 Retrieval Mode CAS Browser E2E', () => {
  let context: BrowserContext;
  let page: Page;

  test.beforeAll(async ({ browser }) => {
    assertPasswordsPresent();
    context = await browser.newContext();
    page = await context.newPage();
  });

  test.afterAll(async () => {
    await context?.close();
  });

  test('E2E-01 Real Login (040.01) + Authoritative GET + R1 DOM Isolation', async () => {
    await page.goto('/admin/login');
    await page.getByLabel('邮箱').fill(userAEmail);
    await page.getByLabel('密码').fill(userAPassword);

    const loginRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/auth/login') && res.request().method() === 'POST'
    );
    await page.getByRole('button', { name: '登录控制台' }).click();
    const loginResp = await loginRespPromise;
    expect(loginResp.status()).toBe(200);
    await expect(page).toHaveURL(/\/admin\/dashboard$/);

    const catRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval') && res.request().method() === 'GET'
    );
    const modeRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );

    await page.goto('/admin/config?tab=1');
    const [catResp, modeResp] = await Promise.all([catRespPromise, modeRespPromise]);
    expect(catResp.status()).toBe(200);
    expect(modeResp.status()).toBe(200);

    const catRaw = await catResp.text();
    expect(catRaw).not.toContain('SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM');
    expect(catRaw).not.toContain('NON_CANONICAL_PROBE_NEVER_IN_DOM');
    const catJson = JSON.parse(catRaw) as { data?: Record<string, unknown> };
    expect(catJson.data).toBeTruthy();
    expect(Object.prototype.hasOwnProperty.call(catJson.data, 'mode')).toBe(false);

    const modeRaw = await modeResp.text();
    expect(modeRaw).not.toContain('SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM');
    const modeJson = JSON.parse(modeRaw) as {
      data: { id: number; value: string; version: number; [k: string]: unknown };
    };
    expect(modeJson.data.id).toBe(101);
    expect(modeJson.data.value).toBe('keyword');
    expect(modeJson.data.version).toBe(7);
    expect(Object.prototype.hasOwnProperty.call(modeJson.data, 'description')).toBe(false);

    const { section, modeSelect } = getSectionControls(page);
    await expect(section.getByText('检索模式（独立版本控制）')).toBeVisible();
    await expect(
      section.getByText('当前已保存设置：keyword (version 7) · 仅展示持久化设置，不承诺运行态已生效')
    ).toBeVisible();
    await expect(modeSelect).toHaveValue('keyword');

    const bodyText = await page.evaluate(() => document.body.innerText);
    expect(bodyText).not.toContain('SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM');
    expect(bodyText).not.toContain('NON_CANONICAL_PROBE_NEVER_IN_DOM');
  });

  test('E2E-02 Full-Page Reset & Other-Field Isolation (C06/C07)', async () => {
    let retrievalModePutCount = 0;
    let aiModelPutCount = 0;
    const onReq = (req: Request) => {
      if (req.method() === 'PUT' && req.url().endsWith('/api/v1/admin/config/retrieval/mode')) {
        retrievalModePutCount += 1;
      }
      if (req.method() === 'PUT' && req.url().endsWith('/api/v1/admin/config/ai_service/model')) {
        aiModelPutCount += 1;
      }
    };
    page.on('request', onReq);

    try {
      const modelInput = page.getByLabel('问答模型');
      const rrfKInput = page.getByLabel('RRF K');
      await expect(modelInput).toHaveValue('synthetic-model');
      await expect(rrfKInput).toHaveValue('60');

      // Use #model-strategy Clear button (onMouseDown preventDefault avoids onBlur auto-save).
      await page.locator('#model-strategy button').nth(1).click();
      await expect(modelInput).toHaveValue('');

      const { modeSelect } = getSectionControls(page);
      await modeSelect.selectOption('hybrid');
      await expect(modeSelect).toHaveValue('hybrid');

      const resetBtn = page.getByRole('button', { name: '重置更改' });
      await expect(resetBtn).toBeEnabled();
      await resetBtn.click();

      await expect(page.getByText('已重置其他配置的未保存更改；检索模式独立保存')).toBeVisible();
      await expect(modelInput).toHaveValue('synthetic-model');
      await expect(rrfKInput).toHaveValue('60');
      await expect(modeSelect).toHaveValue('hybrid');
      expect(retrievalModePutCount).toBe(0);
      expect(aiModelPutCount).toBe(0);
    } finally {
      page.off('request', onReq);
    }
  });

  test('E2E-03 Normal Explicit CAS Save (C02, v7 -> v8)', async () => {
    const { section, saveButton } = getSectionControls(page);
    await expect(saveButton).toBeEnabled();

    const putRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'PUT'
    );
    await saveButton.click();
    const putResp = await putRespPromise;

    const reqBody = JSON.parse(putResp.request().postData() || '{}') as Record<string, unknown>;
    expect(reqBody).toEqual({ value: 'hybrid', expected_version: 7 });

    expect(putResp.status()).toBe(200);
    const cacheControl = putResp.headers()['cache-control'] || '';
    expect(cacheControl.toLowerCase()).toContain('no-store');
    const hdrTrace = putResp.headers()['x-trace-id'] || '';
    expect(hdrTrace).toMatch(/^[0-9a-f]{32}$/);

    const putJson = (await putResp.json()) as {
      trace_id: string;
      data: { id: number; value: string; version: number; [k: string]: unknown };
    };
    expect(putJson.trace_id).toBe(hdrTrace);
    expect(putJson.data.id).toBe(101);
    expect(putJson.data.value).toBe('hybrid');
    expect(putJson.data.version).toBe(8);
    expect(Object.prototype.hasOwnProperty.call(putJson.data, 'description')).toBe(false);

    await expect(
      section.getByText('当前已保存设置：hybrid (version 8) · 仅展示持久化设置，不承诺运行态已生效')
    ).toBeVisible();
    await expect(saveButton).toBeDisabled();
  });

  test('E2E-04 Real Multi-Writer 409 VERSION_CONFLICT Recovery (C03, v8 -> v9 -> v10)', async ({ request }) => {
    const { section, modeSelect, refreshButton, saveButton } = getSectionControls(page);

    const refreshRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );
    await refreshButton.click();
    const refreshResp = await refreshRespPromise;
    expect(refreshResp.status()).toBe(200);

    await modeSelect.selectOption('vector');
    await expect(modeSelect).toHaveValue('vector');

    const loginBResp = await request.post('/api/v1/admin/auth/login', {
      data: { username: userBEmail, password: userBPassword },
    });
    expect(loginBResp.status()).toBe(200);
    const loginBJson = (await loginBResp.json()) as { data: { token: string } };
    const tokenB = loginBJson.data.token;
    expect(tokenB).toBeTruthy();

    const writerBResp = await request.put('/api/v1/admin/config/retrieval/mode', {
      headers: { Authorization: `Bearer ${tokenB}` },
      data: { value: 'graph_hybrid', expected_version: 8 },
    });
    expect(writerBResp.status()).toBe(200);
    const writerBJson = (await writerBResp.json()) as {
      data: { value: string; version: number };
    };
    expect(writerBJson.data.value).toBe('graph_hybrid');
    expect(writerBJson.data.version).toBe(9);

    const conflictPutPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'PUT'
    );
    const autoReloadGetPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );
    await saveButton.click();
    const [conflictPutResp, autoReloadGetResp] = await Promise.all([
      conflictPutPromise,
      autoReloadGetPromise,
    ]);
    expect(conflictPutResp.status()).toBe(409);
    const conflictJson = (await conflictPutResp.json()) as { data: { error_code: string } };
    expect(conflictJson.data.error_code).toBe('VERSION_CONFLICT');
    expect(autoReloadGetResp.status()).toBe(200);

    await expect(
      section.getByText('配置版本已变更：当前权威值 graph_hybrid (v9)，本地草稿 vector。')
    ).toBeVisible();
    await expect(modeSelect).toHaveValue('vector');
    await expect(saveButton).toBeDisabled();

    const confirmBtn = section.getByRole('button', { name: '确认使用最新基线覆盖保存' });
    await expect(confirmBtn).toBeVisible();
    await confirmBtn.click();
    await expect(saveButton).toBeEnabled();

    const recoverPutPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'PUT'
    );
    await saveButton.click();
    const recoverPutResp = await recoverPutPromise;
    expect(recoverPutResp.status()).toBe(200);
    const recoverJson = (await recoverPutResp.json()) as {
      data: { value: string; version: number };
    };
    expect(recoverJson.data.value).toBe('vector');
    expect(recoverJson.data.version).toBe(10);

    await expect(
      section.getByText('当前已保存设置：vector (version 10) · 仅展示持久化设置，不承诺运行态已生效')
    ).toBeVisible();
  });

  test('E2E-05 Controlled UNKNOWN_COMMIT + Explicit Discard Draft Dialog (C05)', async () => {
    const { section, modeSelect, refreshButton, discardButton, saveButton } = getSectionControls(page);

    const refreshRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );
    await refreshButton.click();
    expect((await refreshRespPromise).status()).toBe(200);

    await modeSelect.selectOption('keyword');
    await expect(modeSelect).toHaveValue('keyword');

    let interceptedOnce = false;
    await page.route('**/api/v1/admin/config/retrieval/mode', async (route) => {
      if (route.request().method() === 'PUT' && !interceptedOnce) {
        interceptedOnce = true;
        await route.fulfill({
          status: 503,
          contentType: 'application/json',
          body: JSON.stringify({
            code: 503,
            message: '保存结果待核实',
            data: { error_code: 'UNKNOWN_COMMIT' },
            timestamp: '2026-11-22T00:00:00Z',
            trace_id: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          }),
        });
        return;
      }
      await route.continue();
    });

    try {
      await saveButton.click();
      await expect(
        section.getByText(
          '保存结果待核实（上次保存结果未能核实，草稿已保留；可先刷新查看当前设置，确认后才可另发新命令）'
        )
      ).toBeVisible();
      await expect(modeSelect).toHaveValue('keyword');
      await expect(saveButton).toBeDisabled();
    } finally {
      await page.unroute('**/api/v1/admin/config/retrieval/mode');
    }

    await discardButton.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText('丢弃检索模式草稿')).toBeVisible();
    await expect(dialog.getByText('仅丢弃本地草稿，不代表上次保存失败或成功')).toBeVisible();

    const discardGetPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );
    await dialog.getByRole('button', { name: '确认丢弃本地草稿' }).click();
    expect((await discardGetPromise).status()).toBe(200);

    await expect(
      section.getByText('当前已保存设置：vector (version 10) · 仅展示持久化设置，不承诺运行态已生效')
    ).toBeVisible();
    await expect(modeSelect).toHaveValue('vector');
    await expect(section.getByText(/保存结果待核实/)).toBeVisible();
  });

  test('E2E-06 Real Multi-Tab Browser storage Event Session Switch (C09/R3)', async ({ request }) => {
    const { section, modeSelect, refreshButton } = getSectionControls(page);

    const refreshRespPromise = page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
    );
    await refreshButton.click();
    expect((await refreshRespPromise).status()).toBe(200);

    await modeSelect.selectOption('hybrid');
    await expect(modeSelect).toHaveValue('hybrid');

    const page2 = await context.newPage();
    try {
      await page2.goto('/admin/config?tab=1');
      await expect(page2.locator('#retrieval-mode-independent-cas')).toBeVisible();

      const loginBResp = await request.post('/api/v1/admin/auth/login', {
        data: { username: userBEmail, password: userBPassword },
      });
      expect(loginBResp.status()).toBe(200);
      const loginBJson = (await loginBResp.json()) as { data: { token: string } };
      const tokenB = loginBJson.data.token;
      expect(tokenB).toBeTruthy();

      const tab1SwitchGetPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/admin/config/retrieval/mode') && res.request().method() === 'GET'
      );
      await page2.evaluate((tok: string) => {
        window.localStorage.setItem('admin_token', tok);
      }, tokenB);
      expect((await tab1SwitchGetPromise).status()).toBe(200);

      await expect(
        section.getByText('当前已保存设置：vector (version 10) · 仅展示持久化设置，不承诺运行态已生效')
      ).toBeVisible();
      await expect(modeSelect).toHaveValue('vector');

      await page2.evaluate(() => {
        window.localStorage.removeItem('admin_token');
      });
      await expect(page).toHaveURL(/\/admin\/login$/);
    } finally {
      await page2.close();
    }
  });
});
