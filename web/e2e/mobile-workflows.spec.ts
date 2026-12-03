import { expect, test, type Page } from "@playwright/test";

const adminEmail = process.env.GOMARKET_E2E_ADMIN_EMAIL!;
const adminPassword = process.env.GOMARKET_E2E_ADMIN_PASSWORD!;
const managerEmail = process.env.GOMARKET_E2E_MANAGER_EMAIL!;
const managerPassword = process.env.GOMARKET_E2E_MANAGER_PASSWORD!;

test.afterEach(async ({ page }) => {
  const signOut = page.getByRole("button", { name: /Sign out/ });
  if (await signOut.count()) {
    await signOut.click();
    await expect(page.getByText("You have signed out.")).toBeVisible();
  }
});

test("administrator can inspect mobile inventory and account access", async ({ page }) => {
  await signIn(page, adminEmail, adminPassword);
  await expect(page.getByRole("heading", { name: "Products" })).toBeVisible();
  await expectNoHorizontalOverflow(page);

  await page.getByRole("button", { name: /Inventory/ }).click();
  await expect(page.getByRole("heading", { name: "Inventory" })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Warehouse" }).locator("option")).toHaveCount(3);
  await expect(page.getByRole("heading", { name: "Lot balances" })).toBeVisible();
  await expectNoHorizontalOverflow(page);

  await page.getByRole("tab", { name: /Movement history/ }).click();
  await expect(page.getByRole("heading", { name: "Movement history" })).toBeVisible();
  await page.getByRole("tab", { name: "Audit trail" }).click();
  await expect(page.getByRole("heading", { name: "Audit trail" })).toBeVisible();

  await page.getByRole("button", { name: /Team/ }).click();
  await expect(page.getByRole("heading", { name: "Team & access" })).toBeVisible();
  const managerCard = page.getByRole("article").filter({ hasText: managerEmail });
  await expect(managerCard).toBeVisible();
  await managerCard.getByRole("button", { name: "Manage access" }).click();
  await expect(page.getByRole("dialog", { name: "Manage account" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: /Manager/ })).toBeChecked();
  await page.getByRole("button", { name: "Cancel" }).click();

  await page.getByRole("button", { name: /Inventory/ }).click();
  await page.getByRole("button", { name: /Receive stock/ }).click();
  await expect(page.getByRole("dialog", { name: "Receive stock" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Confirm receipt" })).toBeDisabled();
  await page.getByRole("button", { name: "Cancel" }).click();

  await page.getByRole("button", { name: "Adjust", exact: true }).first().click();
  await expect(page.getByRole("dialog", { name: "Adjust inventory" })).toBeVisible();
  await expect(page.getByLabel("Product lot *")).toBeVisible();
  await expect(page.getByLabel("Quantity change *")).toBeVisible();
  await expect(page.getByLabel("Reason *")).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await page.getByRole("button", { name: "Cancel" }).click();
});

test("manager sees only granted inventory scope on mobile", async ({ page }) => {
  await signIn(page, managerEmail, managerPassword);
  await expect(page.getByRole("heading", { name: "Products" })).toBeVisible();
  await expect(page.getByRole("button", { name: /Team/ })).toHaveCount(0);

  await page.getByRole("button", { name: /Inventory/ }).click();
  await expect(page.getByRole("heading", { name: "Inventory" })).toBeVisible();
  const warehouseOptions = page.getByRole("combobox", { name: "Warehouse" }).locator("option");
  await expect(warehouseOptions).toHaveCount(2);
  await expect(warehouseOptions.nth(1)).toHaveText(/MAIN/);
  await expect(page.getByRole("tab", { name: "Audit trail" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Lot balances" })).toBeVisible();
  await expectNoHorizontalOverflow(page);
});

async function signIn(page: Page, email: string, password: string) {
  await page.goto("/");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByText("Session active")).toBeVisible();
}

async function expectNoHorizontalOverflow(page: Page) {
  const dimensions = await page.evaluate(() => ({
    viewport: document.documentElement.clientWidth,
    content: document.documentElement.scrollWidth,
  }));
  expect(dimensions.content, `document width ${dimensions.content} exceeds viewport ${dimensions.viewport}`).toBeLessThanOrEqual(dimensions.viewport);
}
