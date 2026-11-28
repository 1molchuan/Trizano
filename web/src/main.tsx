import {
  Outlet,
  RouterProvider,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { AppSidebar } from "~/components/AppSidebar";
import { NewSession } from "~/components/NewSession";
import { SessionView } from "~/components/session/SessionView";
import { Toaster } from "~/components/Toaster";
import { Sidebar, SidebarInset, SidebarProvider, SidebarRail } from "~/components/ui/sidebar";
import { runSync } from "~/state/sync";

import "~/hooks/useTheme";
import "./index.css";

const SIDEBAR_WIDTH_KEY = "molchuan:sidebar-width";
const SIDEBAR_MIN_WIDTH = 13 * 16;
const MAIN_MIN_WIDTH = 40 * 16;

const rootRoute = createRootRoute({
  component: () => (
    <SidebarProvider className="h-dvh! min-h-0!" defaultOpen>
      <Sidebar
        side="left"
        collapsible="offcanvas"
        className="border-border border-r bg-card text-foreground"
        resizable={{
          minWidth: SIDEBAR_MIN_WIDTH,
          shouldAcceptWidth: ({ nextWidth, wrapper }) => wrapper.clientWidth - nextWidth >= MAIN_MIN_WIDTH,
          storageKey: SIDEBAR_WIDTH_KEY,
        }}
      >
        <AppSidebar />
        <SidebarRail />
      </Sidebar>
      <SidebarInset className="min-h-0">
        <Outlet />
      </SidebarInset>
      <Toaster />
    </SidebarProvider>
  ),
});

interface NewSessionSearch {
  node?: string;
  workspace?: string;
}

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  validateSearch: (search: Record<string, unknown>): NewSessionSearch => ({
    ...(typeof search.node === "string" ? { node: search.node } : {}),
    ...(typeof search.workspace === "string" ? { workspace: search.workspace } : {}),
  }),
  component: function IndexPage() {
    const { node, workspace } = indexRoute.useSearch();
    // Remount when the sidebar picks another place, so the choices start from it.
    return <NewSession key={`${node}/${workspace}`} nodeHint={node} workspaceHint={workspace} />;
  },
});

const sessionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/s/$node/$session",
  component: function SessionPage() {
    const { node, session } = sessionRoute.useParams();
    return <SessionView nodeId={node} sessionName={`sessions/${session}`} />;
  },
});

const router = createRouter({ routeTree: rootRoute.addChildren([indexRoute, sessionRoute]) });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

void runSync();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
