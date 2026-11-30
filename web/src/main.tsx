import {
  Outlet,
  RouterProvider,
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";

import { AppSidebar, SidebarCommands } from "~/components/AppSidebar";
import { CommandPalette } from "~/components/CommandPalette";
import { FilePicker } from "~/components/FilePicker";
import { NewSession } from "~/components/NewSession";
import { NotificationCoordinator } from "~/components/NotificationCoordinator";
import { PairingRequests } from "~/components/PairingRequests";
import { SignIn } from "~/components/SignIn";
import { SessionView } from "~/components/session/SessionView";
import { useOpenSettings } from "~/components/settings/navigation";
import { SettingsModal } from "~/components/settings/SettingsModal";
import { TerminalPage } from "~/components/terminal/TerminalPage";
import { UsageView } from "~/components/usage/UsageView";
import { Toaster } from "~/components/Toaster";
import { Button } from "~/components/ui/button";
import { ConfirmHost } from "~/components/ui/confirm";
import { Sidebar, SidebarInset, SidebarProvider, SidebarRail } from "~/components/ui/sidebar";
import { useSettingsEffects } from "~/hooks/useSettingsEffects";
import { getDesktopState, isDesktop } from "~/lib/desktop";
import { bootAndConnectStandalone } from "~/lib/desktopAuth";
import { useCommand } from "~/lib/keybindings";
import { checkSignIn, useAuth } from "~/state/auth";
import { resetAppStore } from "~/state/store";
import { runSync } from "~/state/sync";

import "~/hooks/useTheme";
import "./index.css";

const SIDEBAR_WIDTH_KEY = "molchuan:sidebar-width";
const SIDEBAR_MIN_WIDTH = 13 * 16;
const MAIN_MIN_WIDTH = 40 * 16;

interface RootSearch {
  /** The settings page shown over the current page. */
  settings?: string;
}

const rootRoute = createRootRoute({
  validateSearch: (search: Record<string, unknown>): RootSearch =>
    typeof search.settings === "string" ? { settings: search.settings } : {},
  component: function Root() {
    const { settings } = rootRoute.useSearch();
    const openSettings = useOpenSettings();
    useCommand("settings.open", () => openSettings("general"));
    useCommand("shortcuts.show", () => openSettings("keybindings"));
    return (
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
        <SidebarCommands />
        <PairingRequests />
        <CommandPalette />
        <FilePicker />
        <NotificationCoordinator />
        {settings !== undefined && <SettingsModal section={settings} />}
      </SidebarProvider>
    );
  },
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

const usageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/usage",
  component: UsageView,
});

// Settings live over whatever page is open; their old paths open them over the new-session page.
const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  beforeLoad: () => {
    throw redirect({ to: "/", search: { settings: "general" } });
  },
});

const settingsSectionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/$section",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/", search: { settings: params.section } });
  },
});

const router = createRouter({
  routeTree: rootRoute.addChildren([indexRoute, sessionRoute, terminalRoute, usageRoute, settingsRoute, settingsSectionRoute]),
});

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
  useSettingsEffects();
  useEffect(() => {
    if (!isDesktop()) {
      void checkSignIn();
      return;
    }
    void (async () => {
      try {
        const st = await getDesktopState();
        if (st.mode === "unset") {
          // First launch: go straight to dual-mode onboarding (Standalone vs Remote Sync).
          useAuth.setState({ me: null, error: undefined });
          return;
        }
        if (st.mode === "standalone") {
          const { device } = await bootAndConnectStandalone({
            port: st.standalone.port,
            listenAll: st.standalone.listenAll,
            deviceTitle: st.deviceTitle,
          });
          useAuth.setState({ me: device, error: undefined });
          return;
        }
        await checkSignIn();
      } catch (err) {
        useAuth.setState({ me: undefined, error: err instanceof Error ? err.message : String(err) });
      }
    })();
  }, []);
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
    if (error && isDesktop()) {
      return <SignIn connectionError={error} />;
    }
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
    <ConfirmHost />
  </StrictMode>,
);
