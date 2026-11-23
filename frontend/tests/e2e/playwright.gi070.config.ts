import { defineConfig, devices } from '@playwright/test';

const baseURL = process.env.E2E_BASE_URL || 'http://127.0.0.1:4173';

export default defineConfig({
  testDir: '.',
  testMatch: /retrieval-mode-cas\.spec\.ts/,
  workers: 1,
  retries: 0,
  timeout: 90_000,
  expect: {
    timeout: 15_000,
  },
  outputDir: process.env.E2E_OUTPUT_DIR || 'test-results/gi070-artifacts',
  reporter: [
    ['list'],
    ['json', { outputFile: process.env.E2E_JSON_REPORT || 'test-results/gi070-e2e.json' }],
  ],
  use: {
    baseURL,
    trace: 'off',
    video: 'off',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
      },
    },
  ],
});
