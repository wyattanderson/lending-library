import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw/http";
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
afterEach(cleanup);
afterAll(() => server.close());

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
  let release!: () => void;
  const response = new Promise<void>((resolve) => {
    release = resolve;
  });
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
