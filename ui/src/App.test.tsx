import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw/http";
import { setupServer } from "msw/node";
import { vi, afterAll, afterEach, beforeAll, expect, it } from "vitest";
import { App } from "./App";
import { createEnvironment } from "./lib/relay";
import { handlers } from "./mocks/handlers";

const server = setupServer(...handlers);
beforeAll(() => {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  cleanup();
  server.resetHandlers();
});
afterAll(() => server.close());

function deferredResponse() {
  let release!: () => void;
  const response = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { response, release };
}

it("renders a schema-backed overview and opens a loan from its Relay fragment", async () => {
  const user = userEvent.setup();
  render(<App environment={createEnvironment()} />);
  expect(
    await screen.findByRole("heading", { name: "Workshop overview" }),
  ).toBeVisible();
  expect(screen.getByRole("link", { name: "Overdue 5" })).toHaveAttribute(
    "href",
    "/loans?filter=OVERDUE",
  );
  await user.click(screen.getByRole("button", { name: "Cordless drill" }));
  expect(screen.getByRole("dialog")).toHaveTextContent("Marcus Chen");
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("keeps the current rows visible and disables pagination until the next page loads", async () => {
  const user = userEvent.setup();
  render(<App environment={createEnvironment()} />);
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

it("shows cached member details while each loan section loads", async () => {
  const user = userEvent.setup();
  render(<App environment={createEnvironment()} />);
  await user.click(await screen.findByRole("link", { name: "Members" }));
  const member = await screen.findByRole("link", { name: "Marcus Chen" });
  const active = deferredResponse();
  const history = deferredResponse();
  const requests: string[] = [];
  server.use(
    http.post("*/graphql", async ({ request }) => {
      const { operationName } = (await request.clone().json()) as {
        operationName: string;
      };
      requests.push(operationName);
      await (operationName === "membersActiveLoansQuery"
        ? active.response
        : history.response);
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
    expect(requests.sort()).toEqual([
      "membersActiveLoansQuery",
      "membersHistoryQuery",
    ]);
  } finally {
    active.release();
    history.release();
  }
});

it("loads the two member loan lists independently and retries only failed history", async () => {
  const user = userEvent.setup();
  let activeRequests = 0;
  let historyRequests = 0;
  const active = deferredResponse();
  server.use(
    http.post("*/graphql", async ({ request }) => {
      const { operationName } = (await request.clone().json()) as {
        operationName: string;
      };
      if (operationName === "membersActiveLoansQuery") {
        activeRequests++;
        await active.response;
      }
      if (operationName === "membersHistoryQuery" && ++historyRequests === 1) {
        return HttpResponse.json({
          data: { member: { id: "member-0", loanHistory: null } },
          errors: [{ message: "Unavailable", path: ["member", "loanHistory"] }],
        });
      }
    }),
  );
  render(<App environment={createEnvironment()} />);
  await user.click(await screen.findByRole("link", { name: "Members" }));
  await user.click(await screen.findByRole("link", { name: "Marcus Chen" }));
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
  expect(historyRequests).toBe(2);
  expect(activeRequests).toBe(1);
});
