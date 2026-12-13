# Client Internals

> 🌐 **English** · [简体中文](Client-Internals-zh.md)

This page documents the tech stack, module layout, and key implementation details of Trizano's clients (Web, Kotlin Android, and the native MyGo client with its desktop shell) for contributors modifying the frontend, mobile app, or desktop shell. For the event-sync state machine, see [Event Sync](Event-Sync.md); for authentication and tickets, see [Security](Security.md).

## Web Client (`web/`)

The Web client is a single-page application used in browsers. (The desktop app no longer embeds it: the window shows the native client below; the web client remains the page the Hub serves at `/`.) Its UI primitives derive from t3code `v0.0.22`, while all business logic and state management are rewritten directly against this repository's Protobuf contracts.

### Baseline, Licensing, and Stack

- **Upstream baseline**: Forked from t3code `v0.0.22`, retaining `web/src/components/ui/` (unstyled `@base-ui/react` primitives and shadcn-style wrappers) and the theme CSS tokens / layout variables in `web/src/index.css`. All application components and stores have been rewritten to consume types generated in `@trizano/proto`.
- **Licensing and branding**: The repository is licensed under AGPL-3.0 while retaining `web/LICENSE-t3code` (MIT license notice) for the retained t3code files, without using T3 brand names, icons, or visual assets.
- **Core dependencies (`web/package.json`)**: React 19, Vite 8, TanStack Router, Tailwind CSS v4 (`@tailwindcss/vite`), zustand 5, `@connectrpc/connect-web` + `@bufbuild/protobuf`, `@xterm/xterm` 6, and `monaco-editor` + `shiki` / `@shikijs/monaco`.
- **Path alias and build output**: `web/tsconfig.json` maps `~/*` to `web/src/*`. During development, `web/vite.config.ts` serves on `127.0.0.1:5733` and proxies `/trizano.hub.v1.` and `/nodes/` (including WebSockets) to `TRIZANO_HUB` (default `http://127.0.0.1:47900`). `vite build` writes artifacts to `server/hub/webui/dist`, which both the Hub (`-tags embedweb`) and desktop app (reusing `server/hub/webui`) embed. `server/hub/webui/webui.go` serves `/assets/*` with `Cache-Control: private, max-age=31536000, immutable`, and returns a short development notice when built without `embedweb`.

### RPC Transports and Directory Layout

`web/src/rpc/client.ts` creates two Connect transports:

- **Hub client (`hub`)**: Targets `window.location.origin` and binds `AuthService`, `DeviceService`, `NodeService`, `EventService`, `OrchestrationService`, and `UsageService`.
- **Node client (`nodeApi(nodeId)`)**: Cached per Node ID, creating a Connect transport with `baseUrl` set to `${window.location.origin}/nodes/${nodeId}` and binding `AgentService`, `WorkspaceService`, `SessionService`, `TerminalService`, `PortService`, `BrowserService`, `SystemService`, `FileService`, `GitService`, `ReviewService`, and `UsageService`.
- **Unified auth-expiry interceptor**: Every transport shares `signOutWhenRefused`. Whether a unary call fails or a server-stream throws `Code.Unauthenticated` mid-stream (for example, when a device is revoked), it clears `useAuth`'s `me` state to trigger sign-out and store reset.

| Directory | Responsibility |
|---|---|
| `web/src/rpc/` | Connect transports and per-service client factories (`client.ts`) |
| `web/src/state/` | Global zustand store (`store.ts`), event sync (`sync.ts`, `timeline.ts`), split tree (`split.ts`), workbench panes (`panes.ts`), review state (`review.ts`), overlay stack (`overlay.ts`), auth (`auth.ts`) |
| `web/src/lib/` | Bridge to the old desktop shell (`desktop.ts`, `desktopAuth.ts`; unused by the native desktop app and kept until the web client is removed), keyboard shortcuts (`keybindings.ts`), notifications, settings, syntax highlighting (`highlight.ts`), cross-platform path normalization (`paths.ts`), frontend build-update checks (`webBuild.ts`) |
| `web/src/components/ui/` | Base UI primitives retained from t3code |
| `web/src/components/session/` | Main Session view, timeline, Composer, Approval cards, Discussion Rooms, split stage (`SplitStage.tsx`) |
| `web/src/components/panes/` | Right tabbed workbench (Terminal, Files, Diff, Background Tasks, Services, Managed Browser & annotations, Side Chat) |
| `web/src/components/ide/` | Standalone full-window IDE (`IdeWindow.tsx`, `Workbench.tsx`, `EditorArea.tsx`, `ScmView.tsx`, `IdeAgentPanel.tsx`) |
| `web/src/components/editor/` | Lazy-loaded Monaco wrapper (`index.tsx`, `monaco-core.ts`, `monaco.ts`, `EditorView.tsx`, review hunk view) |
| `web/src/components/machines/`, `usage/`, `settings/`, `terminal/`, `sidebar/` | Machine topology & live probes, usage stats, settings modal (including per-Node `AgentPoolScope` in `AgentSettings.tsx`, preserved across settings saves via `patchNodeSettings` in `settings/nodes.ts`), full-screen terminal, main sidebar |

### Monaco IDE and Split-Pane Tree

![Built-in Monaco IDE workbench mode](../assets/shots/ide.png)

- **Standalone IDE window and lazy Monaco**: Routes `/ide` and `/ide/$node/$workspace` render the full-window `IdeWindow` (hiding the main app sidebar; mobile viewports prompt the user to switch to a desktop screen instead of loading the editor). `Workbench.tsx` uses a VS Code–style layout: activity bar + primary sidebar (Explorer, Search, Source Control, Review, Extensions), central editor area + bottom terminal panel, side agent conversation panel, and status bar. The editor entry (`web/src/components/editor/index.tsx`) lazily loads `EditorView.tsx` via `React.lazy`, while `vite.config.ts` splits Monaco into a dedicated `monaco` chunk via `rolldownOptions.output.codeSplitting`. `monaco-core.ts` imports editing features selectively and skips built-in Monarch grammars, delegating syntax highlighting in `monaco.ts` to the shared Shiki instance (`@shikijs/monaco`) while loading only the JSON worker and per-language `LanguageConfiguration` on demand.
- **Binary split tree (`web/src/state/split.ts`)**: The main Agents stage renders inside `SplitStage`, with routes `/` and `/s/$node/$session` mounted under a single pathless `_stage` layout route (`web/src/main.tsx`) so switching focus between panes never unmounts the tree and the URL simply mirrors the focused leaf. The tree supports up to `MAX_PANES = 4` leaves (Sessions or embedded New Session views), clamps split ratios to `[0.15, 0.85]`, enforces a minimum leaf size of `320×260` px, and persists layout in `localStorage` (`trizano:split:v1`). Dragging a Session from the sidebar splits or replaces depending on drop zone; shortcuts are `mod+alt+d` (split right), `mod+alt+shift+d` (split down), and `mod+alt+x` (close pane). Duplicate Sessions are deduplicated automatically, and viewports narrower than `SPLIT_MIN_STAGE_WIDTH = 900` px or mobile devices collapse cleanly to showing only the focused pane.
- **Timeline tool items and search**: Web sets `brief_tools = true` on `Watch` and `GetSessionView` (`state/sync.ts`), so tool items in the store are brief, and diff cards read line counts from `FileChange.additions`/`deletions`. Expanding a brief tool shows its head and tail first while `state/itemDetails.ts` fetches the full item via `SessionService.GetItemDetails`; full items stay out of the store in a per-Session cache (at most 32 items and 4 MiB; the oldest fetched item is evicted first). `TimelineSearchBar.tsx` matches loaded items locally and, debounced by 200 ms, calls `SessionService.SearchItems`, merging the Node's hits (the middle of long outputs, earlier Turns not loaded yet) into the same result list and count. Opening search no longer fetches every Turn; earlier Turns load only when you step onto a hit inside them.

## Android Client (`android/`)

The Android client is a native single-module Kotlin + Jetpack Compose app that generates its RPC layer directly from `proto/` and uses a foreground service to maintain live sync and notifications without requiring Google Mobile Services (GMS).

### Module, Code Generation, and R8 Rules

- **Project layout**: Single `app` module with package name and `applicationId` `top.onemolchuan.code`, `minSdk = 31` (Android 12 / HarmonyOS 4.3), `targetSdk = 34`, `compileSdk = 36`, targeting JVM 17 (`android/app/build.gradle.kts`).
- **Protobuf + Connect generation**: `sourceSets.main.proto` points directly at `../../proto`. The Gradle protobuf plugin generates `java` (`lite`), `kotlin` (`lite`), and `connect-kotlin` clients at build time. `protoc-gen-connect-kotlin` (`0.9.0`, the final release compatible with Kotlin 2.2) resolves to a single jar path via a dedicated Gradle configuration.
- **Required R8 keep rule (`android/app/proguard-rules.pro`)**: Release builds enable `isMinifyEnabled = true` and `isShrinkResources = true`. Because `connect-kotlin` reflects on each message class's static `getDefaultInstance()` to obtain its parser, the following keep rule is mandatory—without it, release APKs fail to parse every message on the event stream:
  ```proguard
  -keepclassmembers class * extends com.google.protobuf.GeneratedMessageLite {
      <fields>;
      public static ** getDefaultInstance();
  }
  ```

### Networking, State Sync, and GMS-Free Background Notifications

- **Networking and Multi-Entry (`net/Hub.kt`, `auth/Account.kt`)**: Uses OkHttp with `GoogleJavaLiteProtobufStrategy` (binary protobuf encoding). The default 10s per-call timeout in `connect-kotlin` is disabled (`timeoutOracle = { null }`) in favor of purpose-specific OkHttpClients: 40s for standard unary calls (covering 25s pairing long-polls), 25s for event streams (paired with the Hub's 10s heartbeat to detect dead streams), 0 ms for `WatchPorts` and WebSockets (never timing out while idle, with 20s WebSocket pings), and 120s for attachments and file transfers. An interceptor enforces `Hello` signature verification and public-key pinning (clock skew ≤ 5 min) before sending any ticket to an Entry, persists renewed tickets from `X-Trizano-Token` automatically, and fails over across Entries using `raceEntries` (250 ms staggered race) and `state/Failover.kt`.
- **App-wide Store and GMS-free foreground service**: Because many Android phones (such as devices without Google services) lack GMS, the app does not depend on FCM or passkeys (authentication uses an Android Keystore P-256 device key paired with `BiometricPrompt`). `TrizanoApp.kt` owns the global `Store` bound to the active sign-in; after sign-in, `MainActivity.kt` starts `ConnectionService` (`notify/ConnectionService.kt`, `FOREGROUND_SERVICE_TYPE_DATA_SYNC`, low-priority `connection` notification channel), which runs `store.sync()` continuously and observes state transitions. When the app is in the background (`!app.foreground.value`):
  - When a non-subagent Session's `session.attention` turns `true`, it fetches the pending `Prompt` and posts a high-priority notification (`waiting` channel). Tool Approvals and plan cards expose inline Allow / Deny action buttons (`PromptActionReceiver` calling `AnswerPrompt`, with Allow setting `setAuthenticationRequired(true)` so the phone must be unlocked); question prompts open the Session on tap.
  - When a running Session finishes or fails, it posts on the `done` channel. Once any client resolves a pending prompt, the corresponding notification cancels automatically.
- **Brief tool items and on-demand details (`state/Store.kt`, `notify/ConnectionService.kt`, `ui/Timeline.kt`)**: Android sets `brief_tools = true` on both `EventService.Watch` and `SessionService.GetSessionView`, and reads diff line counts directly from `FileChange.additions` and `deletions` (`sumToolDiffStats`). In `ToolDetailSheet`, short outputs and inline diffs display immediately; abbreviated outputs (`output_total_bytes > 0`) show head + tail and omitted byte count while automatically fetching the full item via `SessionService.GetItemDetails` (with retry on failure; rendered output stays capped at `DETAIL_OUTPUT_MAX_CHARS = 12_000` trailing characters for Compose layout responsiveness), and omitted diffs (`diff_bytes > 0`) fetch via `GetItemDetails` as well. If the detail sheet stayed open while a running tool streamed ≤ 256 KiB and transitioned to a terminal brief item matching `output_total_bytes`, `canKeepStreamedOutput` keeps the already-streamed output without refetching. Android does not expose a UI for `NodeSettings.agent_pool_scope`.

### Preview Port Forwarding (`net/PreviewForwarder.kt`)

In `PreviewScreen.kt`, Android renders remote dev servers in a local WebView backed by `net/PreviewForwarder.kt`:

- `acquire(nodeId, remotePort)` binds a local `ServerSocket` on `127.0.0.1:<port>` with the exact same port number; if already in use by another process or Node, it throws `IOException` rather than picking a random port, preserving `Host`, CORS, Cookie, and OAuth callback consistency.
- Lifecycle is reference-counted via `Lease`: multiple previews of the same `(nodeId, remotePort)` share one listener, and releasing the last `Lease` stops listening and closes connections without needing an extra foreground service.
- Each accepted local TCP connection opens an independent WebSocket via `Hub.dialPreviewSocket` to `/nodes/{node}/trizano.node.v1.PreviewService/Dial`, sends `DialRequest{open: {port, annotate: true}}` as the first frame, forwards `data` frames bidirectionally, and propagates `close_write` half-closes. If the tunnel fails before any response bytes are written to the local socket, it returns an `HTTP/1.1 502 Bad Gateway` page explaining the error.

## Native Client and Desktop App (`native/`, `desktop-go/`)

Since the desktop app moved off WebView, its UI is drawn by MyGo 1.0 itself (no embedded web page). The same Go code is compiled into the browser build (WebAssembly) that the Hub serves at `/native/`. Two standalone Go modules are involved, and the dependency points one way: `desktop-go → native → server`.

```mermaid
flowchart LR
    subgraph DG["desktop-go (shell)"]
        SHELL["cmd/trizano: window, tray, notifications, updater"]
        STORE["internal/store: hubs.json + device_key.pem"]
        SH["internal/standalone: in-process Hub (default 47910)"]
        FWD["internal/forward: 127.0.0.1:port preview forwarder"]
    end
    subgraph NA["native (UI + connection layer)"]
        APP["app/*: views"]
        CLIENT["client: pairing, Hello pinning, multi-entry"]
        LIVE["live + state: model and Watch sync"]
    end
    LN["Local Node (trizano-h3)"]
    RH["Remote Entry group"]

    SHELL --> APP
    APP --> LIVE --> CLIENT
    CLIENT -->|"vault"| STORE
    CLIENT -->|"connect, ticket"| SH
    CLIENT -->|"connect, ticket"| RH
    SH --> LN
    SHELL --> FWD
    FWD -->|"PreviewService.Dial WS"| SH
    FWD -->|"PreviewService.Dial WS"| RH
```

### `native/` Layout

| Directory | Responsibility |
|---|---|
| `native/state/` | Model contract: signals, `Actions`, `Scope`. Read its package comment before writing a view |
| `native/live/` | Hub sync (the counterpart of `web/src/state/sync.ts` and `timeline.ts`; keep the three implementations in step) |
| `native/client/` | Pairing and sign-in: device key on desktop, cookie + passkey in the browser; multi-entry failover with `Hello` pinning on desktop |
| `native/app/` | One package per piece of UI; colors, sizes and icons come only from `app/theme` and `app/icon` |
| `native/desktop/` | What desktop programs share: the window's view, tray data, notification-click parsing, the mermaid child process (desktop builds only) |
| `native/fixture/`, `native/cmd/shot/` | Sample data and screenshots without a display |
| `native/web/` | The browser shell and its build script (`build.sh`, `prepare-embeds.sh`) |

Every package must compile for the host, `GOOS=windows`, and `GOOS=js GOARCH=wasm`; desktop-only code lives in `//go:build !js` files, and production code must not mention `http.Client` (it would add about 5 MB to the wasm). Check with `cd native && go vet ./... && GOOS=windows go vet ./... && GOOS=js GOARCH=wasm go vet ./... && go test ./...`. MyGo needs GTK 4.14 on Linux, so a window cannot open on older development machines; use `go run ./cmd/shot -o out.png -open mac-mini/s1` to render a screenshot instead.

### Data Directory

The app identifier stays `top.onemolchuan.code.desktop` for backward compatibility, so existing `device_key.pem`, `hubs.json`, `standalone-hub/`, `standalone-node/`, `window-state.json` and `updater.json` keep working across upgrades (`internal/store/paths.go`):

- macOS: `~/Library/Application Support/top.onemolchuan.code.desktop`
- Windows: `%APPDATA%\top.onemolchuan.code.desktop`
- Linux: `$XDG_DATA_HOME/top.onemolchuan.code.desktop` (default `~/.local/share/top.onemolchuan.code.desktop`)

UI preferences (the device settings of the native client) live in `storage.json` in the same directory. The WebView build kept its preferences in the WebView's `localStorage`, which the native client cannot read, so they return to their defaults after upgrading from the WebView build; sign-in, pairing, saved Hubs, standalone data and window position are kept, and the notification mode is carried over once from `hubs.json`.

There is no local proxy any more: the window and the shell share one process, the UI talks to the Hub with a Connect client directly, and the `127.0.0.1:47801` server, the `/_desktop/*` control API and its per-launch secret are gone.

### Standalone and Remote Modes

- **Standalone mode (`internal/standalone/standalone.go`)**: Starts an HTTP/h2c Hub in-process via `hub.New` without a separate `trizano-carbon` sidecar. The Hub is built with `embedweb` and embeds both the web client (`/`) and the native browser build (`/native/`, WebAssembly stored compressed only), like `make hub-release`. Hub data lives in `<dataDir>/standalone-hub/` and local Node data in `<dataDir>/standalone-node/`.
  - Listens on `127.0.0.1:47910` (`store.DefaultStandalonePort`) by default, probing up to 25 consecutive ports on conflict; enabling LAN access (`listenAll = true`) binds `0.0.0.0:<port>`.
  - Before starting, inspects `standalone-hub/hub.lock` and `hub.pid` to terminate any stale process by PID and wait for lock release.
  - `AutoApprove` calls `DecidePairing` on `h.AdminHandler()` over an in-memory `handlerTransport` without spawning a subprocess.
  - Installers staged via `desktop-go/scripts/stage-resources.sh` bundle only the host `trizano-h3` (`resources/<os>-<arch>/`) plus all 6 cross-platform Node binaries (`resources/dist/trizano-h3_<os>_<arch>[.exe]`) so the embedded Hub can bootstrap remote SSH/WSL/Windows Nodes. Before launching the local Node, `internal/standalone` copies the bundled `trizano-h3` into `<dataDir>/standalone-node/bin/<build>/trizano-h3[.exe]` (reusing an existing copy with the same build ID; older builds are cleaned up by the daemon's `pruneBuilds`) so a running local daemon does not lock files in the installation directory during Windows self-updates. Switching to a remote Hub first connects to the new one, and only then stops the Hub and, through `node.Stop`, the local Node; exiting the app only stops the Hub.
- **Remote mode**: Connects to an external Hub (`hubs.json` stores several Hub groups, each with the user's URL plus Roster Entries synced via `ListEntries`). `native/client` performs `Hello` verification and public-key pinning (clock skew ≤ 5 min) before sending any ticket, races Entries with a 250 ms stagger on initial connect or failover, and refreshes the Entry list when `RosterChanged` arrives in the Watch stream; renewed tickets are written back to the vault.

### Native Shell and Preview Forwarding

- **Single instance, tray, and window (`cmd/trizano/main.go`, `tray.go`)**: `mygo.App.RequestSingleInstanceLock()` enforces a single instance and `OnWindowAllClosed` keeps the process in the tray. Closing the window only hides it (the UI's model and event stream live with the window, so destroying it would drop them); without a tray (for example GNOME without an AppIndicator extension) it hides all the same, and launching the app again brings it back. Quitting with unsaved editor changes asks first; closing the window does not. A terminal can open in a window of its own, which shares the main window's model rather than opening a second event stream. The tray menu lists up to 5 "Waiting for you" sessions straight from the UI's model, with counts and the app badge.
- **Notifications and badges (`app/notify`)**: The UI itself posts system notifications, sounds and badges with the same rules as the web client's `lib/notifications.ts`. Clicking a notification jumps to the session through a global callback the shell registers (macOS relaunches the app on a click and only that callback receives it). macOS queries and requests permission against `UNUserNotificationCenter` via `purego/objc` (`cmd/trizano/notify_darwin.go`), injected through `notify.SystemPermission`; Windows and Linux report granted.
- **Auto-updates (`cmd/trizano/updater.go`, `desktop-go/mygo.json`)**: MyGo's `plugins/updater` (Ed25519 signature check against `updates.publicKey`, release notes from `CHANGELOG.md`). Relaunching into an installed update while local Node sessions are still running asks whether to relaunch now, wait until they finish, or cancel; package-manager installs (deb/rpm) do not update themselves.
- **Preview port forwarding (`internal/forward/forward.go`)**: Listens on the same `127.0.0.1:<port>` (an occupied port is an error, never a random one). Each connection dials `PreviewService.Dial` over WebSocket against the current Entry with `client.Hub.DialWS`, using `server/gen` `nodev1.DialRequest`/`DialResponse` frames (`annotate = true`, full `close_write` half-close, HTTP 502 error pages). The browser pane uses it through `browserpane.UseForwarder`.
- **Custom titlebar**: `app/titlebar` reports which side the system window buttons occupy (`c.TitleBar()`) and marks draggable areas (`Element.DragWindow()`); only headers touching the window's top edge drag, and only those in a window corner leave room for the buttons. On Windows the window buttons follow the light/dark theme (`theme.BindWindowButtons`).

### Packaging

`make desktop-go` runs `make native-web` (both web clients into `server/hub/webui/dist`), then `desktop-go/scripts/build.sh`, which puts mermaid and the Word-preview libraries in place (`native/web/prepare-embeds.sh`, copied from `web/node_modules`), stages the six `trizano-h3` programs and calls `mygo build` v1.0.0-beta.6. The Windows installer is compiled through the `scripts/nsis/makensis` patch, which fails the build when a MyGo upgrade changes the script it patches. Requirements: macOS 13, Windows 10, and on Linux GTK 4.14 (Debian 13 / Ubuntu 24.04 or newer); the Linux tray uses D-Bus and no longer needs appindicator. Details and the list of items still checked only on real machines: [docs/desktop-go.md](https://github.com/1molchuan/Trizano/blob/main/docs/desktop-go.md).
