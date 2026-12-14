import { LoadError } from "./routes/__root";
import {
  createRouter,
  RouterProvider,
  type RouterHistory,
} from "@tanstack/react-router";
import { RelayEnvironmentProvider } from "react-relay";
import type { Environment } from "relay-runtime";
import { routeTree } from "./routeTree.gen";

export function createAppRouter(history?: RouterHistory) {
  return createRouter({
    history,
    routeTree,
    defaultPreload: "intent",
    defaultErrorComponent: LoadError,
    scrollRestoration: true,
  });
}

const browserRouter = createAppRouter();

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof browserRouter;
  }
}

export function App({
  environment,
  router = browserRouter,
}: {
  environment: Environment;
  router?: typeof browserRouter;
}) {
  return (
    <RelayEnvironmentProvider environment={environment}>
      <RouterProvider router={router} />
    </RelayEnvironmentProvider>
  );
}
