import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setupServer } from "msw/node";
import { vi, afterAll, afterEach, beforeAll, expect, it } from "vitest";
import { App } from "./App";
import { createEnvironment } from "./lib/relay";
import { handlers } from "./mocks/handlers";

const server = setupServer(...handlers);
beforeAll(() => server.listen({ onUnhandledFrame: "error" }));
afterEach(cleanup);
afterAll(() => server.close());

it("renders a schema-backed overview and opens a loan from its Relay fragment", async () => {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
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
