import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { createEnvironment } from "./lib/relay";
import "./styles.css";

if (import.meta.env.DEV && import.meta.env.MODE === "demo") {
  const { network } = await import("virtual:msw");
  const { handlers } = await import("./mocks/handlers");
  network.configure({ handlers, onUnhandledFrame: "bypass" });
  await network.enable();
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App environment={createEnvironment()} />
  </StrictMode>,
);
