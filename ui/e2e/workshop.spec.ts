import { expect, test } from "@playwright/test";

test("filter loans from a later page and keep overdue loans in Active", async ({
  page,
}) => {
  await page.goto("/loans");
  const filters = page.getByRole("navigation", { name: "Filter loans" });
  const table = page.getByRole("table");
  const next = page.getByRole("button", { name: "Next page" });
  await expect(table.getByText("Returned")).toHaveCount(2);
  await next.click();
  await expect(page).toHaveURL(/after=/);
  await expect(table.getByText("Returned")).toHaveCount(10);

  await filters.getByRole("link", { name: "active" }).click();
  await expect(page).toHaveURL(/\/loans\?filter=ACTIVE$/);
  await expect(table.getByText("Active")).toHaveCount(3);
  await expect(table.getByText("Overdue")).toHaveCount(5);
  await expect(table.getByText("Returned")).toHaveCount(0);
  await expect(next).toHaveCount(0);

  await table.getByRole("link", { name: "Jigsaw" }).click();
  await expect(
    page.getByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to loans" }).click();
  await expect(page).toHaveURL(/\/loans\?filter=ACTIVE$/);
  await filters.getByRole("link", { name: "overdue" }).click();
  await expect(table.getByText("Active")).toHaveCount(0);
  await expect(table.getByText("Overdue")).toHaveCount(5);
  await filters.getByRole("link", { name: "returned" }).click();
  await expect(table.getByText("Returned")).toHaveCount(10);
  await expect(next).toBeEnabled();
});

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
  await expect(
    page.getByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  const back = page.getByRole("link", { name: "Back to member", exact: true });
  await back.click();
  await history.getByRole("button", { name: "Next page" }).click();
  await history.getByRole("link", { name: "Toolbox" }).click();
  await expect(page.getByText("Loan ID · past-loan-10")).toBeVisible();
  await back.click();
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

test("combine equipment filters and keep them through a loan detail visit", async ({
  page,
}) => {
  await page.goto("/equipment?q=eq-");
  await page.getByRole("button", { name: "Next page" }).click();
  const category = page.getByRole("combobox", { name: "Category" });
  const availability = page.getByRole("combobox", { name: "Availability" });
  await category.selectOption({ label: "Power tools" });
  await expect(page.getByRole("row")).toHaveCount(9);
  await expect(page).not.toHaveURL(/after=/);
  await availability.selectOption("ON_LOAN");
  await expect(page.getByRole("row")).toHaveCount(6);
  await expect(page.getByRole("row", { name: /Cordless drill/ })).toContainText(
    "Marcus Chen",
  );
  await page.getByRole("searchbox").fill(" eq-1042 ");
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByRole("row")).toHaveCount(2);
  await page.getByRole("link", { name: "Cordless drill" }).click();
  await page
    .getByRole("region", { name: "Current loan" })
    .getByRole("link", { name: "Marcus Chen" })
    .click();
  await expect(
    page.getByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  await page.reload();
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await page.getByRole("link", { name: "Back to equipment" }).click();
  await expect(category).toHaveValue("category-Power tools");
  await expect(availability).toHaveValue("ON_LOAN");
  await expect(page.getByRole("searchbox")).toHaveValue("eq-1042");
  await availability.selectOption("UNDER_MAINTENANCE");
  await expect(page.getByText("No matching equipment.")).toBeVisible();
  await page.getByRole("searchbox").clear();
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByRole("link", { name: "Table saw" })).toBeVisible();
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

test("lend available equipment and return it for maintenance", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/equipment/equipment-18");
  const current = page.getByRole("region", { name: "Current loan" });
  const history = page.getByRole("region", { name: "Loan history" });
  await current.getByRole("button", { name: "New loan" }).click();
  const dialog = page.getByRole("dialog");
  const member = dialog.getByRole("combobox", { name: "Member" });
  const submit = dialog.getByRole("button", { name: "Open loan" });
  const due = dialog.getByLabel("Due date");
  const expected = await page.evaluate(() => {
    const date = new Date();
    date.setDate(date.getDate() + 7);
    return date.toLocaleDateString("sv-SE");
  });
  await expect(due).toHaveValue(expected);
  await expect(submit).toBeDisabled();
  await member.fill("nina");
  await expect(
    dialog.getByRole("option", { name: /Nina Brooks.*Suspended/ }),
  ).toBeDisabled();
  await member.press("ArrowDown");
  await member.press("Enter");
  await expect(submit).toBeDisabled();
  await member.fill("member-1");
  await dialog.getByRole("option", { name: /Elena Ruiz/ }).click();
  await expect(submit).toBeEnabled();
  await member.fill("Theo");
  await expect(submit).toBeDisabled();
  await expect(dialog.getByRole("option", { name: /Theo Park/ })).toBeVisible();
  await member.press("ArrowDown");
  await member.press("Enter");
  await due.fill("2099-01-02");
  await submit.click();
  await expect(dialog).toHaveCount(0);
  await expect(current.getByText("Theo Park")).toBeVisible();
  await expect(current.getByText("Jan 2, 2099")).toBeVisible();
  await expect(history.getByText("On loan")).toBeVisible();

  const returnItem = current.getByRole("button", { name: "Return item" });
  await returnItem.click();
  await expect(dialog.getByText(/Theo Park/)).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(current.getByText("Theo Park")).toBeVisible();
  await returnItem.click();
  await dialog
    .getByLabel("Equipment condition")
    .selectOption("UNDER_MAINTENANCE");
  await dialog.getByRole("button", { name: "Confirm return" }).click();
  await expect(current.getByText("No current loan.")).toBeVisible();
  await expect(current.getByRole("button")).toHaveCount(0);
  await expect(
    page.getByLabel("Equipment details").getByText("Under maintenance"),
  ).toBeVisible();
  await expect(history.getByText("Theo Park")).toBeVisible();
  await expect(history.getByText("On loan")).toHaveCount(0);
  await history.getByRole("link", { name: "Theo Park" }).click();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Return item" })).toHaveCount(
    0,
  );
});

test("return an overdue item from loan details and refresh the overview", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Cordless drill" }).click();
  await page.getByRole("button", { name: "Return item" }).click();
  await page.getByRole("button", { name: "Confirm return" }).click();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to overview" }).click();
  await expect(page.getByRole("link", { name: "Overdue 4" })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Active loans 7" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "11 available" })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "31 total loans" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: /Marcus Chen returned Cordless drill/ }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Equipment", exact: true }).click();
  await page.getByRole("link", { name: "Cordless drill" }).click();
  await expect(page.getByRole("button", { name: "New loan" })).toBeVisible();
});

test("refresh cached filters and member history after checkout and return", async ({
  page,
}) => {
  const link = (name: string) => page.getByRole("link", { name, exact: true });
  const active = page.getByRole("region", { name: "Active loans" });
  const history = page.getByRole("region", { name: "Borrowing history" });
  await page.goto("/loans?filter=ACTIVE");
  await expect(page.getByRole("table")).toBeVisible();
  await link("Members").click();
  await link("Lucas Martin").click();
  await expect(active.getByText("No active loans.")).toBeVisible();
  await link("Equipment").click();
  await page
    .getByRole("combobox", { name: "Availability" })
    .selectOption("AVAILABLE");
  await link("Bench vise").click();
  await page.getByRole("button", { name: "New loan" }).click();
  await page.getByRole("combobox", { name: "Member" }).fill("Lucas");
  await page.getByRole("option", { name: /Lucas Martin/ }).click();
  await page.getByRole("button", { name: "Open loan" }).click();
  await expect(page.getByRole("button", { name: "Return item" })).toBeVisible();
  await link("Back to equipment").click();
  await expect(page).toHaveURL(/availability=AVAILABLE/);
  await expect(page.getByRole("table")).toBeVisible();
  await expect(link("Bench vise")).toHaveCount(0);

  await link("Members").click();
  await link("Lucas Martin").click();
  await expect(active.getByText("Bench vise")).toBeVisible();
  await expect(history.getByText("On loan")).toBeVisible();
  await link("Loans").click();
  await link("active").click();
  await expect(page).toHaveURL(/filter=ACTIVE/);
  await link("Bench vise").click();
  await page.getByRole("button", { name: "Return item" }).click();
  await page.getByRole("button", { name: "Confirm return" }).click();
  await expect(page.getByText("Returned", { exact: true })).toBeVisible();
  await link("Back to loans").click();
  await expect(page).toHaveURL(/filter=ACTIVE/);
  await expect(page.getByRole("table")).toBeVisible();
  await expect(link("Bench vise")).toHaveCount(0);
  await link("returned").click();
  await expect(
    page
      .getByRole("row")
      .filter({ has: link("Bench vise"), hasText: "Lucas Martin" }),
  ).toBeVisible();
  await link("Members").click();
  await link("Lucas Martin").click();
  await expect(active.getByText("No active loans.")).toBeVisible();
  await expect(history.getByText("Bench vise")).toBeVisible();
  await expect(history.getByText("On loan")).toHaveCount(0);
});

test("keep a member with five open loans visible but unavailable", async ({
  page,
}) => {
  await page.goto("/equipment");
  // Marcus starts with an overdue drill, which also counts toward the limit.
  for (const name of [
    "Bench vise",
    "Bubble level",
    "Claw hammer",
    "Heat gun",
  ]) {
    await page.getByRole("link", { name }).click();
    await page.getByRole("button", { name: "New loan" }).click();
    await page.getByRole("combobox").fill("Marcus");
    await page.getByRole("option", { name: /Marcus Chen/ }).click();
    await page.getByRole("button", { name: "Open loan" }).click();
    await expect(
      page.getByRole("button", { name: "Return item" }),
    ).toBeVisible();
    await page.getByRole("link", { name: "Back to equipment" }).click();
  }
  await page.getByRole("link", { name: "Impact driver" }).click();
  await page.getByRole("button", { name: "New loan" }).click();
  const input = page.getByRole("combobox");
  await input.fill("ma");
  await expect(
    page.getByRole("option", { name: /Marcus Chen.*Loan limit reached/ }),
  ).toBeDisabled();
  await input.press("ArrowUp");
  await input.press("ArrowUp");
  await input.press("Enter");
  await expect(input).toHaveValue("Lucas Martin");
});

test("extend an overdue loan and follow the new date through the workshop", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 810 });
  await page.goto("/");
  await page.getByRole("link", { name: "Overdue 5" }).click();
  await expect(
    page.getByRole("heading", { name: "Loans", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Cordless drill" }).click();
  const extend = page.getByRole("button", { name: "Extend loan" });
  const date = page.getByLabel("New due date");
  await extend.click();
  await date.fill("2099-01-02");
  await page.getByRole("button", { name: "Save extension" }).click();
  await expect(extend).toBeEnabled();
  await expect(page.getByText("Jan 2, 2099")).toBeVisible();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Back to loans" }).click();
  await expect(page).toHaveURL(/filter=OVERDUE/);
  await expect(page.getByRole("table")).toBeVisible();
  await expect(page.getByRole("link", { name: "Cordless drill" })).toHaveCount(
    0,
  );
  await page.getByRole("link", { name: "Overview", exact: true }).click();
  await expect(page.getByRole("link", { name: "Overdue 4" })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Active loans 8" }),
  ).toBeVisible();
  await page
    .getByRole("link", {
      name: /Marcus Chen extended the loan for Cordless drill until Jan 2, 2099/,
    })
    .click();
  await page.getByRole("link", { name: "Cordless drill" }).click();
  const current = page.getByRole("region", { name: "Current loan" });
  await expect(current.getByText("Jan 2, 2099")).toBeVisible();
  await extend.click();
  await expect(date).toHaveAttribute("min", "2099-01-03");
  await expect(date).toHaveValue("2099-01-09");
  await page.getByRole("button", { name: "Save extension" }).click();
  await expect(extend).toBeEnabled();
  await expect(current.getByText("Jan 9, 2099")).toBeVisible();
  await current.getByRole("link", { name: "Marcus Chen" }).click();
  await expect(
    page.getByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Marcus Chen" }).click();
  await expect(
    page.getByRole("region", { name: "Active loans" }).getByText("Jan 9, 2099"),
  ).toBeVisible();
});
