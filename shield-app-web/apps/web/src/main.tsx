import { createRouter, RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { config } from "zod";

import { AppProviders } from "@/app/providers/AppProviders.tsx";
import { RouteError } from "@/components/RouteError.tsx";

import { routeTree } from "./routeTree.gen.ts";

import "./styles/app.css";

// Zod compiles its parsers with `new Function` when it may. The hosted site's policy forbids that
// (hosting/headers.ts), and even zod's test for it is reported as a violation on every load.
config({ jitless: true });

// A part that fails to draw shows its own error in place; the rest of the app keeps working.
const router = createRouter({ routeTree, defaultPreload: "intent", defaultErrorComponent: RouteError });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

const root = document.querySelector("#root");
if (root === null) {
  throw new Error("#root missing from index.html");
}
createRoot(root).render(
  <StrictMode>
    <AppProviders>
      <RouterProvider router={router} />
    </AppProviders>
  </StrictMode>,
);
