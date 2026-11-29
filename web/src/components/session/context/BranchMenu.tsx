import { CheckIcon, FileDiffIcon, GitBranchPlusIcon, SearchIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import type { Branch } from "@molchuan/proto/node/v1/git";

import { confirm } from "~/components/ui/confirm";
import { PopoverPopup } from "~/components/ui/popover";
import { Spinner } from "~/components/ui/spinner";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { switchBranch } from "~/lib/git";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { attempt } from "~/state/toast";

import type { ContextScope } from "./ContextPopover";

const ITEM = "flex h-8 w-full min-w-0 items-center gap-2 rounded-lg px-2.5 text-start text-sm outline-none hover:bg-accent focus-visible:bg-accent";

/** The workspace's branches to switch to, a new branch, and the way to its changes. */
export function BranchMenu({ at }: { at: ContextScope }) {
  const workspace = at.session.workspace;
  const [branches, setBranches] = useState<Branch[]>();
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  // A phone has no room beside the popover: the menu drops under the branch instead.
  const mobile = useIsMobile();

  useEffect(() => {
    void attempt("无法列出分支", () => nodeApi(at.nodeId).git.listBranches({ workspace })).then((res) => res && setBranches(res.branches));
  }, [at.nodeId, workspace]);

  const shown = branches?.filter((b) => b.name.toLowerCase().includes(query.toLowerCase())) ?? [];

  const choose = async (name: string) => {
    if (!(await confirm({ title: `切换到分支 ${name}？`, action: "切换" }))) return;
    if (await switchBranch(at.nodeId, workspace, name)) at.close();
  };
  const create = async () => {
    if (await switchBranch(at.nodeId, workspace, query.trim(), true)) at.close();
  };

  return (
    <PopoverPopup
      side={mobile ? "bottom" : "right"}
      align="start"
      sideOffset={mobile ? 4 : 12}
      initialFocus={input}
      collisionPadding={8}
      className="w-64 rounded-menu bg-popover shadow-panel before:hidden *:data-[slot=popover-viewport]:p-1"
    >
      <label className="flex h-8 items-center gap-2 px-2.5 text-sm">
        {creating ? <GitBranchPlusIcon className="size-4 shrink-0 text-subtle" /> : <SearchIcon className="size-4 shrink-0 text-subtle" />}
        <input
          ref={input}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
            e.preventDefault();
            if (creating && query.trim()) void create();
            else if (!creating && shown[0]) void choose(shown[0].name);
          }}
          placeholder={creating ? "新分支名称，回车创建" : "查找分支…"}
          className="min-w-0 flex-1 bg-transparent outline-none placeholder:text-placeholder"
        />
      </label>
      <div className="my-1 border-border border-t" />
      {!creating && (
        <div className="pane-scroll max-h-64 overflow-y-auto">
          {branches === undefined ? (
            <div className="flex h-8 items-center justify-center">
              <Spinner className="size-4" />
            </div>
          ) : (
            shown.map((b) => (
              <button
                key={b.name}
                type="button"
                disabled={b.current}
                className={cn(ITEM, b.remote && "text-muted-foreground", b.current && "hover:bg-transparent")}
                onClick={() => void choose(b.name)}
              >
                <CheckIcon className={cn("size-3.5 shrink-0", !b.current && "invisible")} />
                <span className="truncate">{b.name}</span>
              </button>
            ))
          )}
          {branches && shown.length === 0 && <p className="px-2.5 py-1.5 text-muted-foreground text-sm">没有匹配的分支</p>}
        </div>
      )}
      <div className="my-1 border-border border-t" />
      {!creating && (
        <button type="button" className={ITEM} onClick={() => setCreating(true)}>
          <GitBranchPlusIcon className="size-4 shrink-0 text-subtle" />
          新建分支…
        </button>
      )}
      <button
        type="button"
        className={ITEM}
        onClick={() => {
          panes.open(at.scope, "diff");
          at.close();
        }}
      >
        <FileDiffIcon className="size-4 shrink-0 text-subtle" />
        查看更改
      </button>
    </PopoverPopup>
  );
}
