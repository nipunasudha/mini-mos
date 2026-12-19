import { defineConfig } from '@playwright/test'

// Runs against a stack that is already up: see `make e2e-web`.
export default defineConfig({
  testDir: 'e2e',
  fullyParallel: true, // every test makes its own client
  forbidOnly: !!process.env.CI,
  timeout: 60_000,
  expect: { timeout: 20_000 }, // a payment takes a few seconds to come back from the bank
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: { baseURL: process.env.WEB_URL ?? 'http://localhost:8084', trace: 'retain-on-failure' },
})
