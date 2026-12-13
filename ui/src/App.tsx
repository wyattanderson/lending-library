import { LoadError } from "./routes/__root";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { RelayEnvironmentProvider } from "react-relay";
import type { Environment } from "relay-runtime";
import { routeTree } from "./routeTree.gen";

const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  defaultErrorComponent: LoadError,
  scrollRestoration: true,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

export function App({ environment }: { environment: Environment }) {
  return (
    <RelayEnvironmentProvider environment={environment}>
      <RouterProvider router={router} />
    </RelayEnvironmentProvider>
  );
}
