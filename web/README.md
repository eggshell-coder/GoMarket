# GoMarket web app

## Local browser workflow tests

The Playwright suite runs against a locally running API/database and web app. It uses existing local administrator and manager accounts and verifies mobile navigation, inventory visibility, audit/team access boundaries, and form layout. It does not submit inventory or access mutations; each test signs out to revoke its refresh session.

From PowerShell, start PostgreSQL, the API, and this app first. Install the browser once if you do not want to use an already-installed Chrome:

```powershell
npx playwright install chromium
```

Then provide local test account credentials in the shell (do not commit them) and run:

```powershell
$env:GOMARKET_E2E_ADMIN_EMAIL = "admin@gomarket.local"
$env:GOMARKET_E2E_ADMIN_PASSWORD = "<local test password>"
$env:GOMARKET_E2E_MANAGER_EMAIL = "manager@gomarket.local"
$env:GOMARKET_E2E_MANAGER_PASSWORD = "<local test password>"
# Optional: reuse the installed Windows Chrome instead of Playwright's browser.
$env:GOMARKET_CHROME_PATH = "C:\Program Files\Google\Chrome\Application\chrome.exe"
npm run e2e
```

The suite uses a 390 × 844 viewport and one worker so the role workflows do not race each other. It fails early with a list of missing credential environment variables. The credentials must belong to disposable local test accounts with the expected admin/manager warehouse access.
