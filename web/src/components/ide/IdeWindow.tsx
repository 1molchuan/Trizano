// The IDE window (docs/ide.md §16): the app's other face, which "IDE ↗" in a
// conversation switches the whole window to, laid out as Cursor's and VS
// Code's workbench, and "Agents 窗口 ↗" switches back from. Without a
// project it shows the welcome page.

import { Link, useNavigate } from "@tanstack/react-router";
import { FolderOpenIcon, FolderPlusIcon, MonitorIcon, ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { InIdeWindow } from "~/components/ide/context";
import { ProjectPicker, useProjects } from "~/components/ide/ProjectPicker";
import { ideLink, type IdePlace } from "~/components/ide/route";
import { StatusBar, TitleBar } from "~/components/ide/WindowBars";
import { Workbench } from "~/components/ide/Workbench";
import { useOpenSettings } from "~/components/settings/navigation";
import { Button } from "~/components/ui/button";
import { Menu, MenuGroup, MenuGroupLabel, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { registerProjectPickerOpener, useIdeCommands } from "~/lib/commands";
import { useSetting } from "~/lib/settings";
import { useAppStore, useNode } from "~/state/store";

const RECENT = 5;

export function IdeWindow({ place }: { place: IdePlace | undefined }) {
  if (useIsMobile()) {
    return (
      <main className="flex flex-1 flex-col items-center justify-center gap-3 bg-background p-6 text-center text-sm">
        <MonitorIcon className="size-6 text-muted-foreground" />
        <p className="text-muted-foreground">IDE 窗口请在电脑上使用</p>
        <Button variant="outline" size="sm" render={<Link to="/" />}>
          返回首页
        </Button>
      </main>
    );
  }
  return (
    <InIdeWindow value={true}>
      <DesktopWindow place={place} />
    </InIdeWindow>
  );
}

function DesktopWindow({ place }: { place: IdePlace | undefined }) {
  const [picking, setPicking] = useState(false);
  const statusBarVisible = useSetting("ideStatusBarVisible");
  const node = useNode(place?.nodeId ?? "");
  const workspace = place && node?.workspaces[place.workspace];
  const live = useAppStore((s) => s.stream === "live");
  const label = workspace ? `${workspace.title} · ${node!.node.title}` : "打开项目…";
  const picker = <ProjectPicker label={label} open={picking} onOpenChange={setPicking} />;
  const welcomeCommands = useIdeCommands(undefined);

  useEffect(() => registerProjectPickerOpener(() => setPicking(true)), []);

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-background text-foreground">
      {place && workspace ? (
        <Workbench key={`${place.nodeId}/${place.workspace}`} place={place} workspace={workspace} picker={picker} />
      ) : (
        <>
          <TitleBar place={place} commands={welcomeCommands}>
            {picker}
          </TitleBar>
          {place && !live ? (
            <div className="flex flex-1 items-center justify-center">
              <Spinner />
            </div>
          ) : place ? (
            <main className="flex flex-1 flex-col items-center justify-center gap-3 text-muted-foreground text-sm">
              找不到这个项目，可能已被移除，或它的机器还没连上
              <Button variant="outline" size="sm" onClick={() => setPicking(true)}>
                打开其他项目
              </Button>
            </main>
          ) : (
            <Welcome onOpenProject={() => setPicking(true)} />
          )}
          {statusBarVisible && <StatusBar />}
        </>
      )}
    </div>
  );
}

/** Cursor's welcome page: the mark, three ways in, and the projects worked on last. */
function Welcome({ onOpenProject }: { onOpenProject: () => void }) {
  const navigate = useNavigate();
  const openSettings = useOpenSettings();
  const projects = useProjects();
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const [all, setAll] = useState(false);
  const [adding, setAdding] = useState<string>();
  const card =
    "flex h-[72px] w-40 cursor-pointer flex-col items-start justify-between rounded-lg border border-border/60 bg-card/60 p-3 text-left text-[13px] outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4 [&_svg]:text-muted-foreground";

  return (
    <main className="pane-scroll flex flex-1 flex-col items-center overflow-y-auto">
      <div className="my-auto flex w-[min(510px,90vw)] flex-col gap-6 py-10">
        <div className="flex flex-col items-start gap-1">
          <div className="flex items-center gap-2.5">
            <img src="/favicon.svg" alt="" className="size-9" />
            <span className="font-semibold text-3xl tracking-tight">Trizano</span>
          </div>
          <button type="button" onClick={() => openSettings("general")} className="ms-12 cursor-pointer text-info-foreground text-xs hover:underline">
            设置
          </button>
        </div>
        <div className="flex gap-3">
          <button type="button" className={card} onClick={onOpenProject}>
            <FolderOpenIcon />
            打开项目
          </button>
          <Menu>
            <MenuTrigger className={card}>
              <FolderPlusIcon />
              新建工作区
            </MenuTrigger>
            <MenuPopup align="start">
              <MenuGroup>
                <MenuGroupLabel>在哪台机器上</MenuGroupLabel>
                {nodeOrder.map((id) => (
                  <MenuItem key={id} disabled={nodes[id]!.node.state !== NodeState.ONLINE} onClick={() => setAdding(id)}>
                    <ServerIcon />
                    {nodes[id]!.node.title}
                  </MenuItem>
                ))}
              </MenuGroup>
            </MenuPopup>
          </Menu>
          <button type="button" className={card} onClick={() => void navigate({ to: "/machines" })}>
            <ServerIcon />
            连接机器
          </button>
        </div>
        {projects.length > 0 && (
          <section className="flex flex-col gap-1 text-[13px]">
            <div className="flex items-center justify-between text-muted-foreground text-xs">
              <span>最近的项目</span>
              {projects.length > RECENT && (
                <button type="button" onClick={() => setAll((a) => !a)} className="cursor-pointer hover:text-foreground">
                  {all ? "收起" : `查看全部 (${projects.length})`}
                </button>
              )}
            </div>
            {(all ? projects : projects.slice(0, RECENT)).map((p) => (
              <button
                key={`${p.nodeId}/${p.workspace.name}`}
                type="button"
                onClick={() => void navigate(ideLink(p.nodeId, p.workspace.name))}
                className="-mx-2 flex cursor-pointer items-center gap-4 rounded-md px-2 py-1 text-left outline-none hover:bg-accent focus-visible:bg-accent"
              >
                <span className="shrink-0">
                  {p.workspace.title} <span className="text-muted-foreground">[{p.nodeTitle}]</span>
                </span>
                <span className="ml-auto min-w-0 truncate text-muted-foreground text-xs [direction:rtl]">
                  <bdi>{p.workspace.path}</bdi>
                </span>
              </button>
            ))}
          </section>
        )}
      </div>
      {adding && (
        <WorkspaceDialog
          nodeId={adding}
          nodeTitle={nodes[adding]!.node.title}
          open
          onOpenChange={(open) => !open && setAdding(undefined)}
          onCreated={(workspace) => void navigate(ideLink(adding, workspace))}
        />
      )}
    </main>
  );
}
