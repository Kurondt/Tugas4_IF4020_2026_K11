import { fileURLToPath } from 'node:url'
import { defineConfig, devices } from '@playwright/test'

const port = 4173
const baseURL = `http://127.0.0.1:${port}`

export default defineConfig({
  testDir: './tests/e2e',
  timeout: 45_000,
  fullyParallel: true,
  reporter: 'list',
  use: { baseURL, trace: 'retain-on-failure' },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', use: { ...devices['Pixel 5'] } },
  ],
  webServer: {
    command: 'go test ./client/tests -run ^TestBrowserFixture$ -count=1',
    cwd: fileURLToPath(new URL('../../', import.meta.url)),
    env: { CKKS_BROWSER_PORT: String(port) },
    url: `${baseURL}/local/health`,
  },
})
