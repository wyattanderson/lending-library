import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  configure,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw/http";
import { setupServer } from "msw/node";
import { vi, afterAll, afterEach, beforeAll, expect, it } from "vitest";
import { createMemoryHistory } from "@tanstack/react-router";
import { App, createAppRouter } from "./App";
import { createEnvironment } from "./lib/relay";
import { handlers, workshopResponse } from "./mocks/handlers";

const server = setupServer(...handlers);
beforeAll(() => {
  // The first Relay response and render can exceed one second on CI runners.
  configure({ asyncUtilTimeout: 3000 });
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  // jsdom exposes the dialog element but doesn't implement its modal methods.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  cleanup();
  server.resetHandlers();
});
afterAll(() => server.close());

function renderApp(path = "/") {
  const router = createAppRouter(
    createMemoryHistory({ initialEntries: [path] }),
  );
  render(<App environment={createEnvironment()} router={router} />);
  return router;
}

function deferredResponse() {
  let release!: () => void;
  const response = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { response, release };
}

it("opens an overdue loan from the overview using the cached Relay data", async () => {
  const user = userEvent.setup();
  renderApp();
  expect(
    await screen.findByRole("heading", { name: "Workshop overview" }),
  ).toBeVisible();
  expect(screen.getByRole("link", { name: "Overdue 5" })).toHaveAttribute(
    "href",
    "/loans?filter=OVERDUE",
  );
  const requests = vi.fn();
  server.use(
    http.post("*/graphql", () => {
      requests();
    }),
  );
  await user.click(screen.getByRole("link", { name: "Cordless drill" }));
  expect(
    await screen.findByRole("heading", { name: "Loan details" }),
  ).toBeVisible();
  expect(screen.getByText("Loan ID · loan-0")).toBeVisible();
  expect(screen.getByText("Overdue")).toBeVisible();
  expect(screen.getByText("EQ-1042")).toBeVisible();
  expect(screen.getByRole("link", { name: "Cordless drill" })).toHaveAttribute(
    "href",
    "/equipment/equipment-0",
  );
  expect(screen.getByRole("link", { name: "Marcus Chen" })).toHaveAttribute(
    "href",
    "/members/member-0",
  );
  expect(
    screen.getByRole("link", { name: "Back to overview" }),
  ).toHaveAttribute("href", "/");
  expect(requests).not.toHaveBeenCalled();
});

it("links the workshop counts to the matching directories", async () => {
  renderApp();
  await screen.findByRole("heading", { name: "Workshop overview" });
  for (const [name, href] of [
    ["Equipment 19", "/equipment"],
    ["Active loans 8", "/loans?filter=ACTIVE"],
    ["Overdue 5", "/loans?filter=OVERDUE"],
    ["Members 12", "/members"],
    ["10 available", "/equipment?availability=AVAILABLE"],
    ["1 under maintenance", "/equipment?availability=UNDER_MAINTENANCE"],
    ["31 total loans", "/loans"],
  ]) {
    expect(screen.getByRole("link", { name })).toHaveAttribute("href", href);
  }
});

it("opens the current loan from recent activity using the cached Relay data", async () => {
  const user = userEvent.setup();
  renderApp();
  const activity = within(
    await screen.findByRole("region", { name: "Recent activity" }),
  );
  expect(activity.getAllByRole("listitem")).toHaveLength(5);
  expect(
    activity.getByRole("link", {
      name: /extended the loan for Angle grinder until/,
    }),
  ).toBeVisible();
  const requests = vi.fn();
  server.use(
    http.post("*/graphql", () => {
      requests();
    }),
  );
  await user.click(
    activity.getByRole("link", { name: /Sarah Kim checked out Jigsaw/ }),
  );
  expect(await screen.findByText("Loan ID · loan-5")).toBeVisible();
  expect(screen.getByText("Active")).toBeVisible();
  expect(screen.getByText("Not returned")).toBeVisible();
  expect(requests).not.toHaveBeenCalled();
});

it("loads a returned loan directly with all three timestamps", async () => {
  renderApp("/loans/loan-6");
  expect(await screen.findByText("Loan ID · loan-6")).toBeVisible();
  expect(screen.getByText("Returned")).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Extend loan" }),
  ).not.toBeInTheDocument();
  const dates = within(screen.getByLabelText("Loan dates"));
  for (const label of ["Checked out", "Due date", "Return date"]) {
    const timestamp = dates
      .getByText(label)
      .nextElementSibling?.querySelector("time");
    expect(timestamp).toHaveAttribute(
      "datetime",
      expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/),
    );
  }
  expect(screen.getByRole("link", { name: "Back to loans" })).toHaveAttribute(
    "href",
    "/loans",
  );
});

it.each([
  ["MemberSuspendedError", "Member suspended.", "SUSPENDED", 0],
  ["LoanLimitReachedError", "Loan limit reached.", "ACTIVE", 5],
] as const)(
  "clears a stale borrower after %s and lets the desk choose another member",
  async (type, message, status, activeLoanCount) => {
    const user = userEvent.setup();
    renderApp("/equipment/equipment-18");
    await user.click(await screen.findByRole("button", { name: "New loan" }));
    const dialog = within(screen.getByRole("dialog"));
    const picker = dialog.getByRole("combobox", { name: "Member" });
    const submit = dialog.getByRole("button", { name: "Open loan" });
    await user.type(picker, "Theo");
    await user.click(await dialog.findByRole("option", { name: /Theo Park/ }));
    server.use(
      http.post(
        "*/graphql",
        () =>
          HttpResponse.json({
            data: {
              checkOutEquipment: {
                __typename: type,
                __isUserError: type,
                message,
                member: { id: "member-8", status, activeLoanCount },
              },
            },
          }),
        { once: true },
      ),
    );
    await user.click(submit);
    expect(await dialog.findByRole("alert")).toHaveTextContent(message);
    expect(submit).toBeDisabled();
    await user.clear(picker);
    await user.type(picker, "Elena");
    await user.click(await dialog.findByRole("option", { name: /Elena Ruiz/ }));
    expect(submit).toBeEnabled();
    expect(dialog.queryByRole("alert")).not.toBeInTheDocument();
  },
);

it.each(["missing", "member-0", "equipment-0"])(
  "treats %s as a missing loan",
  async (id) => {
    renderApp(`/loans/${id}`);
    expect(
      await screen.findByRole("heading", { name: "Loan not found" }),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Back to loans" })).toHaveAttribute(
      "href",
      "/loans",
    );
  },
);

it("keeps the current rows visible and disables pagination until the next page loads", async () => {
  const user = userEvent.setup();
  renderApp();
  await user.click(await screen.findByRole("link", { name: "Members" }));
  const next = await screen.findByRole("button", { name: "Next page" });
  const { response, release } = deferredResponse();
  server.use(
    http.post(
      "*/graphql",
      async () => {
        await response;
      },
      { once: true },
    ),
  );

  await user.click(next);
  expect(await screen.findByRole("status")).toHaveTextContent("Loading…");
  expect(screen.getByText("Amara Davis")).toBeVisible();
  expect(next).toBeDisabled();

  release();
  expect(await screen.findByText("Theo Park")).toBeVisible();
  expect(screen.queryByRole("status")).not.toBeInTheDocument();
  const first = screen.getByRole("button", { name: "First page" });
  expect(first).toBeEnabled();
  // A cached page can finish rendering before click() resolves. Watch for
  // transient overlays as well as the final state.
  const overlays: Node[] = [];
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      for (const node of record.addedNodes) {
        if (node instanceof Element && node.matches('[role="status"]'))
          overlays.push(node);
      }
    }
  });
  observer.observe(document.body, { childList: true, subtree: true });
  await user.click(first);
  expect(await screen.findByText("Amara Davis")).toBeVisible();
  observer.disconnect();
  expect(overlays).toHaveLength(0);
  expect(next).toBeEnabled();
});

it("treats a cached member ID as missing on the equipment page", async () => {
  const router = renderApp("/members");
  await screen.findByRole("link", { name: "Marcus Chen" });
  const requests = vi.fn();
  server.use(
    http.post("*/graphql", () => {
      requests();
    }),
  );
  await act(async () => {
    await router.navigate({
      to: "/equipment/$equipmentId",
      params: { equipmentId: "member-0" },
    });
  });
  expect(
    await screen.findByRole("heading", { name: "Equipment not found" }),
  ).toBeVisible();
  expect(requests).not.toHaveBeenCalled();
});

it("treats an equipment ID as missing on a direct visit to a member page", async () => {
  renderApp("/members/equipment-0");
  expect(
    await screen.findByRole("heading", { name: "Member not found" }),
  ).toBeVisible();
});

it.each([
  ["Marcus Chen", "Member ID · member-0", "Membership status", "Active"],
  ["Cordless drill", "Equipment ID · equipment-0", "Availability", "On loan"],
])(
  "shows the cached identity of %s from a loan before its status arrives",
  async (name, id, label, status) => {
    const user = userEvent.setup();
    renderApp("/loans/loan-0");
    const link = await screen.findByRole("link", { name });
    const initial = deferredResponse();
    const sections = deferredResponse();
    server.use(
      http.post("*/graphql", async ({ request }) => {
        await initial.response;
        return workshopResponse(request, () => sections.response);
      }),
    );

    try {
      await user.click(link);
      expect(await screen.findByRole("heading", { name })).toBeVisible();
      expect(screen.getByText(id)).toBeVisible();
      expect(screen.queryByText(label)).not.toBeInTheDocument();

      initial.release();
      expect(await screen.findByText(label)).toBeInTheDocument();
      expect(screen.getByText(status)).toBeVisible();
      expect(screen.getByText(/Loading .*history…/)).toBeInTheDocument();
    } finally {
      initial.release();
      sections.release();
    }
  },
);

it("shows cached member details while each loan section loads", async () => {
  const user = userEvent.setup();
  renderApp();
  await user.click(await screen.findByRole("link", { name: "Members" }));
  const member = await screen.findByRole("link", { name: "Marcus Chen" });
  const active = deferredResponse();
  const history = deferredResponse();
  const initial = deferredResponse();
  const requests: string[] = [];
  server.use(
    http.post("*/graphql", async ({ request }) => {
      const { operationName } = (await request.clone().json()) as {
        operationName: string;
      };
      requests.push(operationName);
      await initial.response;
      return workshopResponse(request, (field) =>
        field === "activeLoans" ? active.response : history.response,
      );
    }),
  );

  try {
    await user.click(member);
    expect(
      await screen.findByRole("heading", { name: "Marcus Chen" }),
    ).toBeVisible();
    expect(screen.getByText("Member ID · member-0")).toBeVisible();
    expect(screen.getByText("Active")).toBeVisible();
    const loans = within(screen.getByRole("region", { name: "Active loans" }));
    const past = within(
      screen.getByRole("region", { name: "Borrowing history" }),
    );
    expect(loans.getByText("1")).toBeVisible();
    expect(loans.getByRole("status")).toHaveTextContent(
      "Loading active loans…",
    );
    expect(past.getByRole("status")).toHaveTextContent(
      "Loading borrowing history…",
    );

    initial.release();
    active.release();
    expect(await loans.findByText("Cordless drill")).toBeVisible();
    expect(loans.queryByRole("status")).not.toBeInTheDocument();
    expect(past.getByRole("status")).toBeInTheDocument();
    history.release();
    expect(await past.findByText("Angle grinder")).toBeVisible();
    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    await user.click(screen.getByRole("link", { name: "Back to members" }));
    await user.click(await screen.findByRole("link", { name: "Marcus Chen" }));
    expect(await screen.findByText("Angle grinder")).toBeVisible();
    expect(screen.getAllByText("Cordless drill")).toHaveLength(2);
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(requests).toEqual(["membersDetailQuery"]);
  } finally {
    initial.release();
    active.release();
    history.release();
  }
});

it("loads the two member loan lists independently and retries only failed history", async () => {
  const user = userEvent.setup();
  const requests: string[] = [];
  const active = deferredResponse();
  server.use(
    http.post("*/graphql", async ({ request }) => {
      const { operationName } = (await request.clone().json()) as {
        operationName: string;
      };
      requests.push(operationName);
      if (operationName === "membersDetailQuery") {
        return workshopResponse(request, async (field) => {
          if (field === "loanHistory") throw new Error("Unavailable");
          await active.response;
        });
      }
    }),
  );
  renderApp("/members/member-0");
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Couldn’t load borrowing history.",
  );
  expect(screen.getByRole("heading", { name: "Marcus Chen" })).toBeVisible();
  expect(screen.getByText("Loading active loans…")).toBeVisible();
  active.release();
  expect(await screen.findByText("Cordless drill")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("Angle grinder")).toBeVisible();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  expect(requests).toEqual(["membersDetailQuery", "membersHistoryQuery"]);
});

it("reuses the directory's current loan and the overview's overdue loan details", async () => {
  const user = userEvent.setup();
  renderApp();
  await user.click(await screen.findByRole("link", { name: "Equipment" }));
  await screen.findByRole("heading", { name: "Equipment" });
  const item = await screen.findByRole("link", { name: "Cordless drill" });
  const initial = deferredResponse();
  server.use(
    http.post("*/graphql", async ({ request }) => {
      await initial.response;
      return workshopResponse(request);
    }),
  );
  try {
    await user.click(item);
    const current = within(
      await screen.findByRole("region", { name: "Current loan" }),
    );
    expect(current.getByText("Marcus Chen")).toBeVisible();
    expect(current.getByText("Overdue")).toBeVisible();
    expect(screen.getByText("Loading loan history…")).toBeVisible();
  } finally {
    initial.release();
  }
});

it("renders cached equipment while current loan and history load independently", async () => {
  const user = userEvent.setup();
  renderApp("/equipment");
  const item = await screen.findByRole("link", { name: "Cordless drill" });
  const current = deferredResponse();
  const history = deferredResponse();
  const initial = deferredResponse();
  const requests: string[] = [];
  server.use(
    http.post("*/graphql", async ({ request }) => {
      const { operationName } = (await request.clone().json()) as {
        operationName: string;
      };
      requests.push(operationName);
      await initial.response;
      return workshopResponse(request, (field) =>
        field === "currentLoan" ? current.response : history.response,
      );
    }),
  );

  try {
    await user.click(item);
    expect(
      await screen.findByRole("heading", { name: "Cordless drill" }),
    ).toBeVisible();
    expect(screen.getByText("Equipment ID · equipment-0")).toBeVisible();
    const details = within(screen.getByLabelText("Equipment details"));
    expect(details.getByText("EQ-1042")).toBeVisible();
    expect(details.getByText("Power tools")).toBeVisible();
    expect(details.getByText("Serviceable")).toBeVisible();
    expect(screen.getByText("On loan")).toBeVisible();
    const loan = within(screen.getByRole("region", { name: "Current loan" }));
    const past = within(screen.getByRole("region", { name: "Loan history" }));
    expect(loan.getByRole("status")).toHaveTextContent("Loading current loan…");
    expect(past.getByRole("status")).toHaveTextContent("Loading loan history…");
    initial.release();
    current.release();
    expect(await loan.findByText("Marcus Chen")).toBeVisible();
    expect(loan.getByText("Overdue")).toBeVisible();
    expect(past.getByRole("status")).toBeInTheDocument();
    history.release();
    expect(await past.findByText("Marcus Chen")).toBeVisible();

    await user.click(screen.getByRole("link", { name: "Back to equipment" }));
    await user.click(
      await screen.findByRole("link", { name: "Cordless drill" }),
    );
    expect(await screen.findAllByText("Marcus Chen")).toHaveLength(2);
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(requests).toEqual(["equipmentDetailQuery"]);
  } finally {
    initial.release();
    current.release();
    history.release();
  }
});

it.each([
  ["currentLoan", "equipmentCurrentLoanQuery", "Current loan", "Loan history"],
  ["loanHistory", "equipmentHistoryQuery", "Loan history", "Current loan"],
])(
  "retries only the failed equipment %s query",
  async (field, operation, failed, successful) => {
    const user = userEvent.setup();
    renderApp();
    await user.click(await screen.findByRole("link", { name: "Equipment" }));
    await screen.findByRole("heading", { name: "Equipment" });
    const item = await screen.findByRole("link", { name: "Cordless drill" });
    const requests: string[] = [];
    server.use(
      http.post("*/graphql", async ({ request }) => {
        const { operationName } = (await request.clone().json()) as {
          operationName: string;
        };
        requests.push(operationName);
        if (operationName === "equipmentDetailQuery") {
          return workshopResponse(request, async (name) => {
            if (name === field) throw new Error("Unavailable");
          });
        }
      }),
    );
    await user.click(item);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      `Couldn’t load ${failed.toLowerCase()}.`,
    );
    expect(
      screen.getByRole("heading", { name: "Cordless drill" }),
    ).toBeVisible();
    const working = within(screen.getByRole("region", { name: successful }));
    expect(await working.findByText("Marcus Chen")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    const retried = within(screen.getByRole("region", { name: failed }));
    expect(await retried.findByText("Marcus Chen")).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(requests).toEqual(["equipmentDetailQuery", operation]);
  },
);

it.each([
  [
    "/members/member-0",
    "membersDetailQuery",
    "membersHistoryQuery",
    "Borrowing history",
    "Angle grinder",
    "Toolbox",
  ],
  [
    "/equipment/equipment-2",
    "equipmentDetailQuery",
    "equipmentHistoryQuery",
    "Loan history",
    "Elena Ruiz",
    "Oliver Evans",
  ],
])(
  "refetches only history on %s and reuses both pages on Back and Forward",
  async (path, detailQuery, historyQuery, title, first, last) => {
    const user = userEvent.setup();
    const requests: string[] = [];
    const nextPage = deferredResponse();
    server.use(
      http.post("*/graphql", async ({ request }) => {
        const { operationName } = (await request.clone().json()) as {
          operationName: string;
        };
        requests.push(operationName);
        if (operationName === historyQuery) await nextPage.response;
      }),
    );
    const router = renderApp(path);
    const history = within(await screen.findByRole("region", { name: title }));
    await history.findByText(first);
    const next = history.getByRole("button", { name: "Next page" });
    try {
      await user.click(next);
      expect(await history.findByRole("status")).toHaveTextContent("Loading…");
      expect(history.getByText(first)).toBeVisible();
      expect(next).toBeDisabled();
    } finally {
      nextPage.release();
    }
    expect(await history.findByText(last)).toBeVisible();
    await act(async () => router.history.back());
    expect(await history.findByText(first)).toBeVisible();
    await act(async () => router.history.forward());
    expect(await history.findByText(last)).toBeVisible();
    expect(requests).toEqual([detailQuery, historyQuery]);
  },
);

it.each(["success", "rejection", "network failure"])(
  "shows an extension before confirmation and reconciles a %s",
  async (outcome) => {
    const user = userEvent.setup();
    renderApp("/loans/loan-0");
    await user.click(
      await screen.findByRole("button", { name: "Extend loan" }),
    );
    const dialog = within(screen.getByRole("dialog"));
    const due = () =>
      within(screen.getByLabelText("Loan dates"))
        .getByText("Due date")
        .nextElementSibling?.querySelector("time");
    const original = due()?.dateTime;
    const input = dialog.getByLabelText<HTMLInputElement>("New due date");
    const requested = new Date(input.value + "T23:59:59.999").toISOString();
    const pending = deferredResponse();
    server.use(
      http.post(
        "*/graphql",
        async () => {
          await pending.response;
          if (outcome === "network failure") return HttpResponse.error();
          return HttpResponse.json({
            data: {
              extendLoan:
                outcome === "success"
                  ? {
                      __typename: "LoanChange",
                      loan: {
                        id: "loan-0",
                        dueAt: "2099-03-12T10:00:00Z",
                        isOverdue: false,
                      },
                    }
                  : {
                      __typename: "InvalidDueDateError",
                      message: "Choose a later date.",
                    },
            },
          });
        },
        { once: true },
      ),
    );
    try {
      await user.click(dialog.getByRole("button", { name: "Save extension" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(due()).toHaveAttribute("datetime", requested);
      expect(screen.getByText("Active")).toBeVisible();
      expect(screen.getByRole("button", { name: "Extending…" })).toBeDisabled();
      expect(
        screen.getByRole("button", { name: "Return item" }),
      ).toBeDisabled();
    } finally {
      pending.release();
    }

    expect(
      await screen.findByRole("button", { name: "Extend loan" }),
    ).toBeEnabled();
    if (outcome === "success") {
      expect(due()).toHaveAttribute("datetime", "2099-03-12T10:00:00Z");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    } else {
      expect(await screen.findByRole("alert")).toHaveTextContent(
        outcome === "rejection" ? "Choose a later date." : "Couldn’t confirm",
      );
      expect(due()).toHaveAttribute("datetime", original);
      expect(screen.getByText("Overdue")).toBeVisible();
    }
  },
);
