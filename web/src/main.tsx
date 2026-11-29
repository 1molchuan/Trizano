import {
  Outlet,
  RouterProvider,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";

import { AppSidebar } from "~/components/AppSidebar";
import { NewSession } from "~/components/NewSession";
import { PairingRequests } from "~/components/PairingRequests";
import { SignIn } from "~/components/SignIn";
import { SessionView } from "~/components/session/SessionView";
import { TerminalPage } from "~/components/terminal/TerminalPage";
import { Toaster } from "~/components/Toaster";
import { Button } from "~/components/ui/button";
import { Sidebar, SidebarInset, SidebarProvider, SidebarRail } from "~/components/ui/sidebar";
import { checkSignIn, useAuth } from "~/state/auth";
import { resetAppStore } from "~/state/store";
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
        className="border-sidebar-border border-r bg-sidebar text-sidebar-foreground"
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
      <PairingRequests />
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
    // Remount per session, so scroll position and draft stay with the session they belong to.
    return <SessionView key={`${node}/${session}`} nodeId={node} sessionName={`sessions/${session}`} />;
  },
});

const terminalRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/t/$node/$terminal",
  component: function TerminalRoute() {
    const { node, terminal } = terminalRoute.useParams();
    return <TerminalPage nodeId={node} name={`terminals/${terminal}`} />;
  },
});

const router = createRouter({ routeTree: rootRoute.addChildren([indexRoute, sessionRoute, terminalRoute]) });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

/** Shows the app to a signed-in device, kept in sync while it stays signed in. */
function AuthGate() {
  const me = useAuth((s) => s.me);
  const error = useAuth((s) => s.error);
  const signedIn = me?.name;
  useEffect(() => void checkSignIn(), []);
  useEffect(() => {
    if (!signedIn) return;
    const abort = new AbortController();
    void runSync(abort.signal);
    return () => {
      abort.abort();
      resetAppStore();
    };
  }, [signedIn]);

  if (me === undefined) {
    return error ? (
      <main className="flex min-h-dvh flex-col items-center justify-center gap-3 p-4 text-sm">
        <p>无法连接 hub：{error}</p>
        <Button variant="outline" onClick={() => void checkSignIn()}>
          重试
        </Button>
      </main>
    ) : null;
  }
  return me ? <RouterProvider router={router} /> : <SignIn />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <AuthGate />
    <Toaster />
  </StrictMode>,
);
