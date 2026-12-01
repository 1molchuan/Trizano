// The work rail: a conversation's right edge, mirroring the sidebar on the
// left, so the header keeps to where the conversation is. Its head, level
// with the headers, puts the panes away as they are or brings them back
// (Codex App's side panel toggle); under it one toggle per pane, after
// Claude Desktop's pane icons (research2/desktop-panes.md §2), each telling
// apart a pane not open, one open as a tab out of sight, and the one shown;
// and the layout's menu. Of a split it acts on the side last focused. A phone
// has no room for it: PaneMenu in the header instead.

import { Toggle } from "@base-ui/react/toggle";
import {
  EllipsisIcon,
  Maximize2Icon,
  Minimize2Icon,
  PanelRightCloseIcon,
  PanelRightIcon,
  PanelRightOpenIcon,
  XIcon,
} from "lucide-react";
import { Fragment, type ReactNode } from "react";

import { TaskState, type Session } from "@molchuan/proto/node/v1/session";

import { PANE_KINDS, PANES } from "~/components/panes/registry";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { Menu, MenuCheckboxItem, MenuItem, MenuPopup, MenuShortcut, MenuTrigger } from "~/components/ui/menu";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { useCachedGitStatus } from "~/lib/git";
import { BINDINGS, keysLabel, type CommandId } from "~/lib/keybindings";
import { cn } from "~/lib/utils";
import { currentPane, isOpen, isShown, panes, useLayout, usePaneViewOf, type PaneKind } from "~/state/panes";
import { useTasks } from "~/state/store";

const keysOf = (command: CommandId) => BINDINGS.find((b) => b.command === command)!.keys;

const railButton =
  "relative flex size-8 cursor-pointer items-center justify-center rounded-lg text-sidebar-muted-foreground outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sidebar-accent disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-4";

function label(text: string, command?: CommandId): ReactNode {
  if (!command) return text;
  return (
    <span className="flex items-center gap-2">
      {text} <Kbd keys={keysOf(command)} />
    </span>
  );
}

export function WorkRail({ scope, nodeId, session }: { scope: string; nodeId: string; session: Session }) {
  const layout = useLayout(scope);
  // isShown reads the view too; following it here keeps the toggles current.
  const { away } = usePaneViewOf(scope);
  const running = useTasks(nodeId, session.name).some((t) => t.state === TaskState.RUNNING);
  // The diff pane and the context popover keep the status fresh; the dot fetches none.
  const changed = (useCachedGitStatus(nodeId, session.workspace)?.files.length ?? 0) > 0;
  const dots: Partial<Record<PaneKind, string | false>> = {
    tasks: running && "bg-info",
    diff: changed && "bg-warning",
  };
  const empty = layout.columns.length === 0;
  const areaShown = !empty && !away;
  const macDesktop = isMacDesktop();

  return (
    <nav data-work-rail="" aria-label="工作栏" className="hairline-l flex w-(--work-rail-width) shrink-0 flex-col items-center border-divider border-l bg-sidebar max-md:hidden">
      <div
        data-tauri-drag-region={macDesktop ? "" : undefined}
        onMouseDown={macDesktop ? onDesktopDragMouseDown : undefined}
        className="hairline-b flex h-(--workspace-topbar-height) w-full shrink-0 items-center justify-center border-divider border-b"
      >
        <Hint label={label(areaShown ? "收起工作区" : empty ? "打开工作区" : "展开工作区", "pane.toggleArea")} side="left">
          <button type="button" aria-label="工作区" aria-expanded={areaShown} onClick={() => panes.toggleArea(scope)} className={railButton}>
            {areaShown ? <PanelRightCloseIcon /> : <PanelRightOpenIcon />}
          </button>
        </Hint>
      </div>
      <div role="toolbar" aria-orientation="vertical" aria-label="窗格" className="flex flex-col items-center gap-1 py-2">
        {PANE_KINDS.map((kind) => {
          const { title, icon: Icon, command } = PANES[kind];
          const open = isOpen(layout, kind);
          const shown = isShown(scope, kind);
          const dot = dots[kind];
          return (
            <Fragment key={kind}>
              <Hint label={label(`${shown ? "关闭" : open ? "切换到" : "打开"}${title}`, command)} side="left">
                <Toggle
                  pressed={shown}
                  onPressedChange={() => panes.toggle(scope, kind)}
                  aria-label={title}
                  data-open={open || undefined}
                  className={cn(
                    railButton,
                    "data-open:text-sidebar-foreground aria-pressed:bg-sidebar-selected aria-pressed:text-sidebar-foreground",
                  )}
                >
                  <Icon />
                  {/* Shown: a bar on the outer edge; open out of sight: a soft dot under the icon. */}
                  {shown ? (
                    <span aria-hidden className="absolute inset-y-1.5 -right-1.5 w-0.5 rounded-full bg-primary" />
                  ) : (
                    open && <span aria-hidden className="absolute bottom-0.5 left-1/2 size-1 -translate-x-1/2 rounded-full bg-sidebar-foreground/50" />
                  )}
                  {dot && <span aria-hidden className={`absolute top-1 right-1 size-2 rounded-full ring-2 ring-sidebar ${dot}`} />}
                </Toggle>
              </Hint>
              {kind === "tasks" && <span aria-hidden className="my-0.5 h-px w-4 bg-divider" />}
            </Fragment>
          );
        })}
      </div>
      <div className="mt-auto flex flex-col items-center pb-2">
        <Menu>
          <Hint label="窗格布局" side="left">
            <MenuTrigger aria-label="窗格布局" className={railButton}>
              <EllipsisIcon />
            </MenuTrigger>
          </Hint>
          <MenuPopup side="left" align="end" className="w-64">
            <MenuItem disabled={empty} onClick={() => panes.toggleMaximized(scope)}>
              {layout.maximized ? <Minimize2Icon /> : <Maximize2Icon />}
              {layout.maximized ? "还原窗格" : "最大化窗格"}
              <MenuShortcut>{keysLabel(keysOf("pane.maximize"))}</MenuShortcut>
            </MenuItem>
            <MenuItem disabled={empty} onClick={() => panes.closeAll(scope)}>
              <XIcon />
              关闭所有窗格
              <MenuShortcut>{keysLabel(keysOf("pane.closeAll"))}</MenuShortcut>
            </MenuItem>
          </MenuPopup>
        </Menu>
      </div>
    </nav>
  );
}

/** A phone shows one pane at a time, full screen: the panes as one menu in the header. */
export function PaneMenu({ scope }: { scope: string }) {
  // currentPane reads the layout too; following it here keeps the checks current.
  useLayout(scope);
  const { away } = usePaneViewOf(scope);
  return (
    <Menu>
      <MenuTrigger
        aria-label="窗格"
        className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-foreground/75 outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent md:hidden [&_svg]:size-4"
      >
        <PanelRightIcon />
      </MenuTrigger>
      <MenuPopup align="end" className="w-44">
        {PANE_KINDS.map((kind) => {
          const shown = !away && currentPane(scope) === kind;
          return (
            <MenuCheckboxItem
              key={kind}
              checked={shown}
              onCheckedChange={() => (shown ? panes.close(scope, kind) : panes.open(scope, kind))}
            >
              {PANES[kind].title}
            </MenuCheckboxItem>
          );
        })}
      </MenuPopup>
    </Menu>
  );
}
