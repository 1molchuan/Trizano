// Edits a workspace's project scripts, after t3code's ProjectScriptsControl
// (MIT License, see web/LICENSE-t3code).

import { PlusIcon, Trash2Icon } from "lucide-react";
import { useRef, useState } from "react";

import { ScriptIcon, type Workspace } from "@molchuan/proto/node/v1/workspace";

import { Button } from "~/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { Select, SelectItem, SelectPopup, SelectTrigger } from "~/components/ui/select";
import { SCRIPT_ICON_TITLES, SCRIPT_ICONS } from "~/lib/scripts";
import { nodeApi } from "~/rpc/client";
import { attempt } from "~/state/toast";

interface Row {
  key: number;
  id: string;
  name: string;
  command: string;
  icon: ScriptIcon;
}

const ICONS = (Object.keys(SCRIPT_ICONS).map(Number) as ScriptIcon[]).map((icon) => ({ value: icon, label: SCRIPT_ICON_TITLES[icon] }));

let nextKey = 0;
const blank = (): Row => ({ key: nextKey++, id: "", name: "", command: "", icon: ScriptIcon.UNSPECIFIED });

/** initialAdd opens it with an empty row to fill in. */
export function ScriptDialog(props: {
  nodeId: string;
  workspace: Workspace;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initialAdd?: boolean;
}) {
  const added = useRef<HTMLInputElement>(null);
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogPopup className="sm:max-w-2xl" initialFocus={props.initialAdd ? added : undefined}>
        <ScriptForm {...props} added={added} />
      </DialogPopup>
    </Dialog>
  );
}

/** Mounted with each opening, so it starts from the workspace's scripts as they are then. */
function ScriptForm(props: Parameters<typeof ScriptDialog>[0] & { added: React.RefObject<HTMLInputElement | null> }) {
  const [rows, setRows] = useState<Row[]>(() => [
    ...props.workspace.scripts.map((s) => ({ key: nextKey++, id: s.id, name: s.name, command: s.command, icon: s.icon })),
    ...(props.initialAdd ? [blank()] : []),
  ]);
  // A row added here takes the focus; the one initialAdd brings gets it from the dialog.
  const [focused, setFocused] = useState<number>();
  const add = () => {
    const row = blank();
    setRows((rs) => [...rs, row]);
    setFocused(row.key);
  };
  const change = (key: number, patch: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const complete = rows.every((r) => r.name.trim() && r.command.trim());

  const save = async () => {
    const scripts = rows.map(({ id, name, command, icon }) => ({ id, name: name.trim(), command: command.trim(), icon }));
    const res = await attempt("无法保存项目脚本", () =>
      nodeApi(props.nodeId).workspaces.updateWorkspace({ name: props.workspace.name, scripts: { scripts } }),
    );
    if (res) props.onOpenChange(false);
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>项目脚本</DialogTitle>
        <DialogDescription>{props.workspace.title} 的常用命令，在终端窗格里一键运行。</DialogDescription>
      </DialogHeader>
      <DialogPanel className="flex flex-col gap-2">
        {rows.map((row, i) => {
          const Icon = SCRIPT_ICONS[row.icon];
          const last = i === rows.length - 1;
          return (
            <div key={row.key} className="flex items-center gap-2">
              <Select<ScriptIcon> value={row.icon} onValueChange={(icon) => change(row.key, { icon: icon! })} items={ICONS}>
                <SelectTrigger size="sm" className="w-16 min-w-0" aria-label="图标">
                  <Icon className="size-4" />
                </SelectTrigger>
                <SelectPopup>
                  {ICONS.map(({ value, label }) => {
                    const ItemIcon = SCRIPT_ICONS[value];
                    return (
                      <SelectItem key={value} value={value}>
                        <span className="flex items-center gap-2">
                          <ItemIcon className="size-4" />
                          {label}
                        </span>
                      </SelectItem>
                    );
                  })}
                </SelectPopup>
              </Select>
              <Input
                ref={last ? props.added : undefined}
                autoFocus={row.key === focused}
                size="sm"
                className="w-32 shrink-0"
                placeholder="名称"
                aria-label="名称"
                value={row.name}
                onChange={(e) => change(row.key, { name: e.target.value })}
              />
              <Input
                size="sm"
                className="flex-1 font-mono"
                placeholder="命令，例如 pnpm dev"
                aria-label="命令"
                value={row.command}
                onChange={(e) => change(row.key, { command: e.target.value })}
              />
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`删除 ${row.name || "脚本"}`}
                onClick={() => setRows((rs) => rs.filter((r) => r.key !== row.key))}
              >
                <Trash2Icon />
              </Button>
            </div>
          );
        })}
        {rows.length === 0 && <p className="py-4 text-center text-muted-foreground text-sm">还没有项目脚本。</p>}
        <Button variant="ghost" size="sm" className="self-start" onClick={add}>
          <PlusIcon />
          添加脚本
        </Button>
      </DialogPanel>
      <DialogFooter>
        <Button variant="ghost" onClick={() => props.onOpenChange(false)}>
          取消
        </Button>
        <Button disabled={!complete} onClick={() => void save()}>
          保存
        </Button>
      </DialogFooter>
    </>
  );
}
