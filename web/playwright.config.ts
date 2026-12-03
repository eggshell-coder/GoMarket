import { defineConfig } from "@playwright/test";

const requiredEnvironment = [
  "GOMARKET_E2E_ADMIN_EMAIL",
  "GOMARKET_E2E_ADMIN_PASSWORD",
  "GOMARKET_E2E_MANAGER_EMAIL",
  "GOMARKET_E2E_MANAGER_PASSWORD",
];
const missingEnvironment = requiredEnvironment.filter((name) => !process.env[name]);
if (missingEnvironment.length) {
  throw new Error(`Set the local E2E credentials before running Playwright: ${missingEnvironment.join(", ")}`);
}

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  reporter: "list",
  timeout: 45_000,
  expect: { timeout: 8_000 },
  use: {
    baseURL: process.env.GOMARKET_E2E_BASE_URL ?? "http://localhost:3000",
    browserName: "chromium",
    viewport: { width: 390, height: 844 },
    launchOptions: process.env.GOMARKET_CHROME_PATH
      ? { executablePath: process.env.GOMARKET_CHROME_PATH }
      : undefined,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
});
