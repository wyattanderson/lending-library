import { expect, test } from "@playwright/test";

test("follow an overdue loan and change the URL filter", async ({ page }) => {
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Workshop overview" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "View all" }).click();
  await expect(page).toHaveURL(/loans\?filter=OVERDUE/);
  await page.getByRole("button", { name: "Cordless drill" }).click();
  await expect(page.getByRole("dialog")).toContainText("Marcus Chen");
  await page.keyboard.press("Escape");
  await page.getByRole("link", { name: "returned" }).click();
  await page.reload();
  await expect(page.getByRole("button", { name: "Claw hammer" })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Cordless drill" }),
  ).toHaveCount(0);
});

test("search equipment and page through members on mobile", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Workshop overview" }),
  ).toBeVisible();
  await page
    .getByRole("navigation", { name: "Main" })
    .getByText("Equipment")
    .click();
  await page.getByRole("searchbox").fill("drill");
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByRole("row")).toHaveCount(2);
  await expect(page.getByText("Cordless drill")).toBeVisible();
  await page.getByRole("link", { name: "Members" }).click();
  await page.getByRole("button", { name: "Next page" }).click();
  await expect(page.getByRole("row")).toHaveCount(3);
  await page.goBack();
  await expect(page.getByRole("row")).toHaveCount(11);
});
