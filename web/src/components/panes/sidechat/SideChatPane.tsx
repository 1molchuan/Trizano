import { ChevronDownIcon, HistoryIcon, PlusIcon, SearchIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { create } from "zustand";

import { SessionState, type Session } from "@trizano/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { StatusDot, useSessionStatus } from "~/components/SessionBits";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { TitleMenu } from "~/components/session/ChatHeader";
import { PanelChat } from "~/components/session/PanelChat";
import { useChatFocused } from "~/components/session/chatFocus";
import { AnnotationDock } from "~/components/session/composer/AnnotationDock";
import { Composer } from "~/components/session/composer/Composer";
import { ModeMenu } from "~/components/session/composer/ModeMenu";
import { ModelPicker } from "~/components/session/composer/ModelPicker";
import { PlanToggle } from "~/components/session/composer/PlanToggle";
import { sortSessions } from "~/components/sidebar/model";
import { Checkbox } from "~/components/ui/checkbox";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { formatAnnotationsForPrompt } from "~/lib/annotations";
import { isDiscussionSession } from "~/lib/discussion";
import { useCommand } from "~/lib/keybindings";
import type { NewSessionPrefs } from "~/lib/prefs";
import { readText, removeItem, writeText } from "~/lib/safeStorage";
import { legacySideChats, sideKey } from "~/lib/sideChat";
import { mergeSkillCommands, useWorkspaceSkills } from "~/lib/skills";
import { nodeApi } from "~/rpc/client";
import { annotationsStore, useAnnotationsStore, useScopeAnnotations } from "~/state/annotations";
import { draftOf, revokeDraftPreviews, updateDraft, useDraft } from "~/state/drafts";
import { isShown, panes, useLayout, usePaneViewOf } from "~/state/panes";
import { timelineKey, useAppStore, useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

const blankKey = (scope: string) => `sidechat:new:${scope}`;
const useBindings = create<Record<string, string>>(() => ({}));

function selected(scope: string) {
  const id = useBindings.getState()[scope] ?? readText(sideKey(scope), "session") ?? "";
  const [nodeId] = scope.split("/");
  const side = useAppStore.getState().nodes[nodeId!]?.sessions[id];
  return side && !side.archiveTime && (!side.sideSessionOf || timelineKey(nodeId!, side.sideSessionOf) === scope) ? id : "";
}

function select(scope: string, name: string) {
  if (name) writeText(sideKey(scope), name, "session");
  else removeItem(sideKey(scope), "session");
  useBindings.setState({ [scope]: name });
}

export function askInSideChat(scope: string, itemId: string, quote: string) {
  const name = selected(scope);
  const target = name ? timelineKey(scope.split("/")[0]!, name) : blankKey(scope);
  annotationsStore.quoteFrom(target, scope, itemId, quote);
  panes.open(scope, "sidechat");
}

export function openSideChat(scope: string, name: string) {
  select(scope, name);
  panes.open(scope, "sidechat");
}

export function showSideQuote(scope: string, nodeId: string, source: { scope: string; itemId: string }) {
  openSideChat(scope, source.scope.slice(nodeId.length + 1));
  panes.showInTimeline(source.scope, source.itemId);
}

// Move the remaining draft after the first send, including text typed
// during the request. Older versions also kept bound drafts under this key.
function moveDraft(host: string, from: string, target: string) {
  revokeDraftPreviews(from);
  const draft = draftOf(from);
  if (draft.text || draft.attachments.length || draft.prompt) {
    updateDraft(target, (cur) => ({
      ...cur,
      text: [cur.text, draft.text].filter(Boolean).join("\n"),
      attachments: [...cur.attachments, ...draft.attachments],
      prompt: cur.prompt ?? draft.prompt,
    }));
    updateDraft(from, () => ({ text: "", attachments: [] }));
  }
  for (const q of useAnnotationsStore.getState().byScope[from] ?? []) {
    annotationsStore.quoteFrom(target, host, q.source?.itemId ?? q.itemId, q.quote);
  }
  annotationsStore.clear(from);
}

function SideStatus({ nodeId, session }: { nodeId: string; session: Session }) {
  const status = useSessionStatus(nodeId, session);
  return status ? <StatusDot status={status} /> : <AgentIcon agent={session.agent} className="size-3.5" />;
}

export function SideChatPane(props: PaneProps) {
  return <SideChat key={props.scope} {...props} />;
}

function SideChat(props: PaneProps) {
  const { scope, nodeId, paneId, session } = props;
  const node = useNode(nodeId);
  const bound = useBindings((s) => s[scope] ?? readText(sideKey(scope), "session") ?? "");
  const candidate = node?.sessions[bound];
  const belongsHere = (s: Session) => !s.archiveTime && (!s.sideSessionOf || s.sideSessionOf === session.name) && s.name !== session.name;
  const side = candidate && belongsHere(candidate) ? candidate : undefined;
  const name = side?.name ?? "";
  const [searching, setSearching] = useState(false);
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const view = usePaneViewOf(scope);
  const layout = useLayout(scope);
  const visible = isShown(scope, "sidechat");
  const focused = useChatFocused(paneId);
  const toggleSearch = () => setSearching((open) => !open);
  useCommand("session.search", toggleSearch, focused && visible && !!side);
  const [independent, setIndependent] = useState(false);
  const legacy = new Set(legacySideChats(scope));
  const recent = sortSessions(
    Object.values(node?.sessions ?? {}).filter((s) => belongsHere(s) && (s.sideSessionOf || legacy.has(s.name))),
    "activity",
  );

  useEffect(() => {
    moveDraft(scope, `sidechat:${scope}`, name ? timelineKey(nodeId, name) : blankKey(scope));
    setSearching(false);
    setPreview(false);
  }, [scope, nodeId, name]);

  useEffect(() => {
    if (!visible || view.asked !== "sidechat") return;
    const box = root.current;
    if (!box || (name && !side)) return;
    // TipTap mounts its editable node after the placeholder.
    const observer = new MutationObserver(takeFocus);
    function takeFocus() {
      const input = box?.querySelector<HTMLElement>('[data-composer-input][contenteditable="true"]');
      if (!input) return;
      observer.disconnect();
      input.focus();
      panes.focused(scope);
    }
    observer.observe(box, { childList: true, subtree: true, attributes: true, attributeFilter: ["contenteditable"] });
    takeFocus();
    return () => observer.disconnect();
  }, [view.asked, scope, visible, name, !!side]);

  const choose = (next: string) => {
    setIndependent(false);
    openSideChat(scope, next);
  };
  const showMain = () => {
    if (layout.maximized) panes.maximize(scope, null);
    if (view.mode !== "columns") panes.setAway(scope, true);
  };
  const jumpToMain = (itemId: string) => {
    showMain();
    panes.showInTimeline(scope, itemId);
  };
  const quoteToMain = (itemId: string, text: string) => {
    annotationsStore.quoteFrom(scope, timelineKey(nodeId, name), itemId, text);
    showMain();
    toast("已引用到主会话", "可在主会话输入框中查看", { tone: "success", duration: 1800 });
  };

  return (
    <PaneFrame
      scope={scope}
      kind="sidechat"
      title="侧栏对话"
      actions={<PaneButton icon={PlusIcon} label="新建侧栏对话" disabled={busy} onClick={() => choose("")} />}
    >
      <div ref={root} className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex h-9 shrink-0 items-center gap-1 border-b border-divider px-2 text-sm">
          <Menu>
            <MenuTrigger
              aria-label="最近的侧栏对话"
              disabled={busy}
              className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-lg text-subtle hover:bg-accent"
            >
              <HistoryIcon className="size-4" />
            </MenuTrigger>
            <MenuPopup align="start" className="max-h-80 w-64 overflow-y-auto">
              {recent.length === 0 && <MenuItem disabled>暂无侧栏对话</MenuItem>}
              {recent.map((s) => (
                <MenuItem key={s.name} onClick={() => choose(s.name)}>
                  <SideStatus nodeId={nodeId} session={s} />
                  <span className="min-w-0 flex-1 truncate">{s.title}</span>
                  {s.name === name && <span className="text-subtle text-xs">当前</span>}
                </MenuItem>
              ))}
            </MenuPopup>
          </Menu>
          {side ? (
            <>
              <SideStatus nodeId={nodeId} session={side} />
              <TitleMenu key={name} nodeId={nodeId} session={side} embedded onSearch={toggleSearch} />
              {side.sideSessionOf && side.handoff ? (
                <button
                  type="button"
                  aria-expanded={preview}
                  title="预览首次发送时的主会话快照"
                  className="ms-auto flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => setPreview((open) => !open)}
                >
                  快照 · 第 {side.handoff.cutoffTurn} 轮
                  <ChevronDownIcon className={preview ? "size-3 rotate-180" : "size-3"} />
                </button>
              ) : (
                <span className="ms-auto shrink-0 text-xs text-muted-foreground">
                  {side.forkedAtTurn > 0 ? `分叉自第 ${side.forkedAtTurn} 轮` : "独立提问"}
                </span>
              )}
              <PaneButton icon={SearchIcon} label="搜索侧栏对话" onClick={toggleSearch} />
            </>
          ) : (
            !isDiscussionSession(session) && (
              <label className="flex cursor-pointer items-center gap-2 text-xs">
                <Checkbox checked={!independent} disabled={busy} onCheckedChange={(checked) => setIndependent(!checked)} />
                带上主会话快照
              </label>
            )
          )}
        </header>
        {preview && side?.handoff && (
          <pre className="pane-scroll max-h-[35%] shrink-0 overflow-auto whitespace-pre-wrap break-words border-b border-divider bg-muted/40 px-4 py-3 text-xs leading-relaxed text-muted-foreground">
            {side.handoff.preview}
          </pre>
        )}
        {name ? (
          <PanelChat
            key={name}
            nodeId={nodeId}
            agents={node?.agents ?? []}
            sessionName={name}
            side={{ host: scope, paneId, visible, searching, closeSearch: () => setSearching(false), quoteToMain, jumpToMain }}
          />
        ) : isDiscussionSession(session) ? (
          <p className="m-auto text-sm text-muted-foreground">讨论室暂不支持侧栏对话</p>
        ) : (
          <SideStart {...props} independent={independent} busy={busy} setBusy={setBusy} jump={jumpToMain} choose={choose} />
        )}
      </div>
    </PaneFrame>
  );
}

function SideStart({
  nodeId,
  paneId,
  scope,
  session,
  workspace,
  independent,
  busy,
  setBusy,
  choose,
  jump,
}: PaneProps & {
  independent: boolean;
  busy: boolean;
  setBusy: (busy: boolean) => void;
  choose: (name: string) => void;
  jump: (item: string) => void;
}) {
  const agents = useNode(nodeId)?.agents ?? [];
  const [picked, setPicked] = useState<NewSessionPrefs>();
  const choice = picked ?? { agent: session.agent, model: session.model, options: session.options, mode: session.mode, plan: session.plan };
  const agent = agents.find((a) => a.id === choice.agent);
  const skills = useWorkspaceSkills(nodeId, workspace.name);
  const draft = blankKey(scope);
  const { text, attachments } = useDraft(draft);
  const quotes = useScopeAnnotations(draft);
  const created = useRef("");
  useEffect(() => () => revokeDraftPreviews(draft), [draft]);

  const bindCreated = (name: string) => {
    moveDraft(scope, draft, timelineKey(nodeId, name));
    choose(name);
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col px-4 pb-3">
      <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 overflow-y-auto py-4">
        <p className="max-w-72 text-center text-xs leading-relaxed text-muted-foreground">
          {independent ? "仅带上你引用的片段和已附加的笔记、计划。" : "首次发送时截取主会话上下文。追问沿用这份快照，长对话优先保留近期内容。"}
        </p>
      </div>
      <Composer
        text={text}
        onTextChange={(next) => updateDraft(draft, (d) => ({ ...d, text: typeof next === "function" ? next(d.text) : next }))}
        attachments={attachments}
        onAttachmentsChange={(next) =>
          updateDraft(draft, (d) => ({ ...d, attachments: typeof next === "function" ? next(d.attachments) : next }))
        }
        placeholder={quotes.length ? "就所选片段提问…" : independent ? "输入独立问题…" : "接着主会话提问…"}
        running={false}
        disabled={busy || !agent}
        uploadNodeId={nodeId}
        paneId={paneId}
        menu={{ nodeId, workspace: workspace.name, commands: mergeSkillCommands(agent?.commands ?? [], skills) }}
        above={
          <AnnotationDock
            annotations={quotes}
            onJump={(id) => jump(quotes.find((q) => q.itemId === id)?.source?.itemId ?? id)}
            onHover={() => {}}
            onRemove={(id) => annotationsStore.remove(draft, id)}
            onClear={() => annotationsStore.clear(draft)}
          />
        }
        onSend={async (words, uploads) => {
          if (busy) return false;
          setBusy(true);
          const res = await attempt("无法创建侧栏对话", () =>
            nodeApi(nodeId).sessions.createSession({
              workspace: workspace.name,
              sideSessionOf: session.name,
              skipSideContext: independent,
              worktreePath: session.worktreePath,
              readOnly: session.readOnly,
              knowledgePins: session.knowledgePins,
              ...choice,
              text: formatAnnotationsForPrompt(quotes, words),
              attachments: uploads.map((a) => a.id),
              title: words.trim().slice(0, 50) || `${session.title} · 侧栏`,
            }),
          );
          setBusy(false);
          if (!res?.session) return false;
          putSession(nodeId, res.session);
          if (res.session.state === SessionState.FAILED) {
            bindCreated(res.session.name);
            toast("首条消息发送失败，草稿已保留", res.session.error, { tone: "error" });
            return false;
          }
          created.current = res.session.name;
          for (const q of quotes) annotationsStore.remove(draft, q.id);
          return true;
        }}
        onDelivered={() => bindCreated(created.current)}
        footer={
          agent && (
            <>
              <ModelPicker
                nodeId={nodeId}
                agents={agents}
                value={choice}
                paneId={paneId}
                onChange={(next) => {
                  const switched = agents.find((a) => a.id === next.agent);
                  if (switched)
                    setPicked({ ...choice, ...next, ...(choice.agent === next.agent ? {} : { mode: switched.defaultMode, plan: false }) });
                }}
              />
              <ModeMenu paneId={paneId} agent={agent} value={choice.mode} onChange={(mode) => setPicked({ ...choice, mode })} />
              <PlanToggle agent={agent} value={choice.plan} onChange={(plan) => setPicked({ ...choice, plan })} />
            </>
          )
        }
      />
    </div>
  );
}
