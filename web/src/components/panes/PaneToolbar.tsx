// The pane toggles at the header's right end, after Claude Desktop
// (research2/desktop-panes.md §2); a phone gets them as one menu.

import { Toggle } from "@base-ui/react/toggle";
import { EllipsisIcon, GlobeIcon, Maximize2Icon, PanelRightIcon, XIcon } from "lucide-react";
import { Fragment } from "react";

import { TaskState, type Session } from "@molchuan/proto/node/v1/session";

import { PANE_KINDS, PANES } from "~/components/panes/registry";
import { Hint } from "~/components/ui/hint";
import { Menu, MenuCheckboxItem, MenuItem, MenuPopup, MenuSeparator, MenuShortcut, MenuTrigger } from "~/components/ui/menu";
import { useCachedGitStatus } from "~/lib/git";
import { BINDINGS, keysLabel, type CommandId } from "~/lib/keybindings";
import { currentPane, isOpen, layoutOf, panes, useLayout, usePanes, usePaneViewOf, type PaneKind } from "~/state/panes";
import { useTasks } from "~/state/store";

const keysOf = (command: CommandId) => keysLabel(BINDINGS.find((b) => b.command === command)!.keys);

/** Maximizes the pane opened last, bringing the panes back if they were away, or restores the maximized one. */
export function toggleMaximized(scope: string) {
  const kind = currentPane(scope);
  if (layoutOf(usePanes.getState(), scope).maximized) return panes.maximize(scope, null);
  if (!kind) return;
  panes.open(scope, kind);
  panes.maximize(scope, kind);
}

export function PaneToolbar({ scope, nodeId, session }: { scope: string; nodeId: string; session: Session }) {
  const layout = useLayout(scope);
  const running = useTasks(nodeId, session.name).some((t) => t.state === TaskState.RUNNING);
  // The diff pane and the context popover keep the status fresh; the dot fetches none.
  const changed = (useCachedGitStatus(nodeId, session.workspace)?.files.length ?? 0) > 0;
  const dots: Partial<Record<PaneKind, string | false>> = {
    tasks: running && "bg-info",
    diff: changed && "bg-warning",
  };
  const view = usePaneViewOf(scope);
  const empty = layout.columns.length === 0;

  return (
    <>
      <div role="toolbar" aria-label="窗格" className="flex items-center gap-1 max-md:hidden">
        {PANE_KINDS.map((kind) => {
          const { title, icon: Icon, command } = PANES[kind];
          const open = isOpen(layout, kind);
          const dot = !open && dots[kind];
          return (
            <Fragment key={kind}>
              <Hint label={open ? `隐藏${title}` : `显示${title} · ${keysOf(command)}`} side="bottom">
                <Toggle
                  pressed={open}
                  onPressedChange={() => panes.toggle(scope, kind)}
                  aria-label={title}
                  className="relative flex size-7 cursor-pointer items-center justify-center rounded-lg text-foreground/75 outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-accent aria-pressed:text-foreground [&_svg]:size-4"
                >
                  <Icon />
                  {dot && <span aria-hidden className={`absolute top-1 right-1 size-1.5 rounded-full ${dot}`} />}
                </Toggle>
              </Hint>
              {kind === "tasks" && <span aria-hidden className="mx-0.5 h-4 w-px bg-border" />}
            </Fragment>
          );
        })}
        <Menu>
          <MenuTrigger
            aria-label="更多窗格操作"
            className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-foreground/75 outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4"
          >
            <EllipsisIcon />
          </MenuTrigger>
          <MenuPopup align="end" className="w-56">
            <MenuItem disabled={empty} onClick={() => panes.closeAll(scope)}>
              <XIcon />
              关闭所有窗格
              <MenuShortcut>{keysOf("pane.closeAll")}</MenuShortcut>
            </MenuItem>
            <MenuItem disabled={empty} onClick={() => toggleMaximized(scope)}>
              <Maximize2Icon />
              {layout.maximized ? "还原" : "最大化"}
              <MenuShortcut>{keysOf("pane.maximize")}</MenuShortcut>
            </MenuItem>
            <MenuSeparator />
            <MenuItem disabled>
              <GlobeIcon />
              浏览器预览（以后）
            </MenuItem>
          </MenuPopup>
        </Menu>
      </div>
      {/* A phone shows one pane at a time, full screen. */}
      <Menu>
        <MenuTrigger
          aria-label="窗格"
          className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-foreground/75 outline-none hover:bg-accent hover:text-foreground data-popup-open:bg-accent md:hidden [&_svg]:size-4"
        >
          <PanelRightIcon />
        </MenuTrigger>
        <MenuPopup align="end" className="w-44">
          {PANE_KINDS.map((kind) => {
            const shown = !view.away && currentPane(scope) === kind;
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
    </>
  );
}
