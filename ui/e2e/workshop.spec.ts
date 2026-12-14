import { expect, test } from "@playwright/test";

test("follow an overdue loan and change the URL filter", async ({ page }) => {
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Workshop overview" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "View all" }).click();
  await expect(page).toHaveURL(/loans\?filter=OVERDUE/);
  await expect(page.getByRole("heading", { name: "Loans" })).toBeVisible();
  await page.getByRole("link", { name: "Cordless drill" }).click();
  await expect(page).toHaveURL(/\/loans\/loan-0\?filter=OVERDUE$/);
  await expect(page.getByRole("link", { name: "Marcus Chen" })).toBeVisible();
  await expect(page.getByText("Overdue", { exact: true })).toBeVisible();
  await page.reload();
  await page.getByRole("link", { name: "Back to loans" }).click();
  await expect(page).toHaveURL(/loans\?filter=OVERDUE$/);
  await page.getByRole("link", { name: "returned" }).click();
  await page.reload();
  await expect(page.getByRole("link", { name: "Claw hammer" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Cordless drill" })).toHaveCount(
    0,
  );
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

test("open a member and page through their full borrowing history", async ({
  page,
}) => {
  await page.goto("/members");
  await page.getByRole("link", { name: "Marcus Chen" }).click();
  await expect(page).toHaveURL(/\/members\/member-0$/);
  await expect(
    page.getByRole("heading", { name: "Marcus Chen" }),
  ).toBeVisible();
  await expect(page.getByText("Member ID · member-0")).toBeVisible();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();

  const active = page.getByRole("region", { name: "Active loans" });
  const history = page.getByRole("region", { name: "Borrowing history" });
  await expect(active.getByRole("row")).toHaveCount(2);
  await expect(active.getByText("Overdue")).toBeVisible();
  await expect(history.getByText("Cordless drill")).toBeVisible();
  await history.getByRole("link", { name: "Angle grinder" }).click();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to member" }).click();
  await history.getByRole("button", { name: "Next page" }).click();
  await history.getByRole("link", { name: "Toolbox" }).click();
  await expect(page.getByText("Loan ID · past-loan-10")).toBeVisible();
  await page.getByRole("link", { name: "Back to member" }).click();
  await expect(history.getByText("Toolbox")).toBeVisible();
  await expect(active.getByText("Cordless drill")).toBeVisible();
  await page.reload();
  await expect(history.getByRole("row")).toHaveCount(3);
  await history.getByRole("button", { name: "First page" }).click();
  await expect(history.getByRole("row")).toHaveCount(11);
});

test("show empty and missing member records and keep the directory page", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/members");
  await page.getByRole("link", { name: "Nina Brooks" }).click();
  await expect(page.getByText("Suspended", { exact: true })).toBeVisible();
  await expect(page.getByText("No active loans.")).toBeVisible();
  await expect(page.getByText("No borrowing history.")).toBeVisible();
  await page.getByRole("link", { name: "Back to members" }).click();
  await page.getByRole("button", { name: "Next page" }).click();
  await page.getByRole("link", { name: "Theo Park" }).click();
  await expect(page.getByText("On loan")).toBeVisible();
  await page.getByRole("link", { name: "Back to members" }).click();
  await expect(page.getByRole("row")).toHaveCount(3);
  await page.goto("/members/missing");
  await expect(
    page.getByRole("heading", { name: "Member not found" }),
  ).toBeVisible();
});

test("page through an item's history and return to the filtered equipment page", async ({
  page,
}) => {
  await page.goto("/equipment?q=EQ-");
  await page.getByRole("button", { name: "Next page" }).click();
  await page.getByRole("link", { name: "Orbital sander" }).click();
  await expect(
    page.getByRole("heading", { name: "Orbital sander" }),
  ).toBeVisible();
  await expect(page.getByText("Equipment ID · equipment-2")).toBeVisible();
  const details = page.getByLabel("Equipment details");
  await expect(details.getByText("EQ-1048")).toBeVisible();
  await expect(details.getByText("Power tools")).toBeVisible();
  await expect(details.getByText("Serviceable")).toBeVisible();
  const current = page.getByRole("region", { name: "Current loan" });
  const history = page.getByRole("region", { name: "Loan history" });
  await expect(current.getByText("James Wilson")).toBeVisible();
  await expect(current.getByText("Overdue")).toBeVisible();
  await expect(history.getByRole("row")).toHaveCount(11);
  await history.getByRole("link", { name: "Elena Ruiz" }).click();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await history.getByRole("button", { name: "Next page" }).click();
  await history.getByRole("link", { name: "Oliver Evans" }).click();
  await page.reload();
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await expect(history.getByText("Oliver Evans")).toBeVisible();
  await expect(current.getByText("James Wilson")).toBeVisible();
  await page.reload();
  await expect(history.getByRole("row")).toHaveCount(2);
  await history.getByRole("button", { name: "First page" }).click();
  await expect(history.getByRole("row")).toHaveCount(11);
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await expect(page.getByRole("searchbox")).toHaveValue("EQ-");
  await expect(page.getByRole("row")).toHaveCount(10);
  await expect(
    page.getByRole("link", { name: "Orbital sander" }),
  ).toBeVisible();
});

test("show available, maintenance, and missing equipment on mobile", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/equipment/equipment-18");
  await expect(page.getByText("Available", { exact: true })).toBeVisible();
  await expect(page.getByText("No current loan.")).toBeVisible();
  await expect(page.getByText("No loan history.")).toBeVisible();
  await page.goto("/equipment/equipment-14");
  const details = page.getByLabel("Equipment details");
  await expect(details.getByText("Condition")).toBeVisible();
  await expect(details.getByText("Under maintenance")).toBeVisible();
  await expect(page.getByText("No current loan.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Marcus Chen" })).toBeVisible();
  await page.goto("/equipment/missing");
  await expect(
    page.getByRole("heading", { name: "Equipment not found" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await expect(page.getByRole("searchbox")).toBeVisible();
});

test("reopen a returned loan on mobile and follow both related records", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/loans?filter=RETURNED");
  await page.getByRole("button", { name: "Next page" }).click();
  await page.getByRole("button", { name: "Next page" }).click();
  await expect(page.getByRole("link", { name: "Toolbox" })).toBeVisible();
  const list = page.url();
  await page.getByRole("link", { name: "Toolbox" }).click();
  await expect(
    page.getByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  await page.reload();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Toolbox" }).click();
  await expect(page.getByRole("heading", { name: "Toolbox" })).toBeVisible();
  await page.goBack();
  await page.getByRole("link", { name: "Marcus Chen" }).click();
  await expect(
    page.getByRole("heading", { name: "Marcus Chen" }),
  ).toBeVisible();
  await page.goBack();
  await page.getByRole("link", { name: "Back to loans" }).click();
  await expect(page).toHaveURL(list);
  await expect(page.getByRole("link", { name: "Toolbox" })).toBeVisible();
});
