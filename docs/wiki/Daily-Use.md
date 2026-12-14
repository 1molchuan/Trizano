# Daily Use

> 🌐 **English** · [简体中文](Daily-Use-zh.md)

This guide covers the features you will use every day—from timelines, message queuing, steering, and approvals to persistent terminals, review diffs, IDE mode, multi-session splits, live web annotations, host monitoring, client differences, and keyboard shortcuts.

> [!NOTE]
> The Trizano UI is currently in Chinese. Labels below show the English meaning followed by the exact Chinese text displayed in the interface.
>
> The screenshots on this page were taken from the web client. The desktop app draws the same UI natively, so it looks the same apart from the small differences tracked in `docs/plans/native-ui-deviations.md`.

---

## Conversation Timeline and Messaging

![Main session timeline and composer](../assets/shots/session.png)

### Reading the Timeline

Every Session renders its history Turn by Turn:

- **Active Turns expand inline**: You see elapsed thinking time (「已思考 N 秒」), while consecutive similar tool calls (such as multiple file reads or searches) group into a single live counter. As soon as a Turn finishes it collapses into a single summary line (「已工作 …」), its to-do list included, above the final reply; click it to see the steps. Collapsing never shifts the page while you are scrolled up reading.
- **Tool outputs and edit diff cards**: Edit diff cards show only the changed sections with 3 lines of context above and below (plus accurate line numbers), rather than the entire file; click the file path on the card to open the full file. Short tool outputs appear immediately when you expand a tool row; very long outputs show the beginning and end right away while loading the full text automatically (with a retry option if loading fails), and oversized diffs load on demand when opened.
- **To-dos**: When the agent keeps a to-do list (Claude's task list, a Codex plan, or Antigravity's steps), a chip above the composer shows **「待办 3/7」** (**「已完成 7/7」** once all are done); click it for the full list. It goes away when you send your next message and returns when the agent updates its list.
- **Sticky user prompts**: While scrolling through a long reply, the prompt for the current Turn pins to the top of the viewport for context.
- **On-demand loading and search**: Opening a Session loads the latest 2 Turns; scroll to the top to load older Turns. Click the Session title or press `⌘/Ctrl+F` for **in-session search**: the Node searches the whole Session (including the middle of long outputs and earlier Turns that are not loaded yet), the count includes hits in earlier Turns, and those Turns load only when you step onto such a hit with previous/next.
- **Subagent overlay**: When an agent delegates work to a Subagent session, a status card appears inline showing its progress. Click it to inspect the full Subagent stream or continue chatting in an overlay; the sidebar also displays parent/child Sessions as a tree (hover a parent's icon to expand or collapse it), and hovering a Session shows its machine, Workspace, and Git Worktree branch.
- **Sidebar grouping and filters**: The funnel above the Session list groups it by **Machine** (「机器」), **Workspace** (「工作区」), **Time** (「时间」), or **Status** (「状态」), sets the sort, picks what rows show (time, child Sessions, and a second line with Workspace, machine, or branch), and filters by status, agent, machine, or archived Sessions; **Collapse all** (「全部收起」) folds every Workspace but keeps the open Session in view. Click the group name to fold the whole list. An expanded parent always lists its child Sessions that run, wait for you, failed, are unread, or are open; of the rest it lists 5 (3 or all in **Settings → General → Sidebar**) and folds the others into **N more child Sessions** (「还有 N 个子会话」), each click listing 20 more; child Sessions are sorted newest created first. Each Workspace lists its 6 latest Sessions first, but a Session that runs, waits for you, failed, is unread, or is open never hides behind **More** (「更多」), and opening a Session scrolls the sidebar to it; a folded or hidden child Session reports its status on its parent's row. **Search** (「搜索」) in the navigation, `mod+K`, or `/` opens the command palette.
- **Sorting and archiving**: The sidebar sorts by **Recent activity** (「最近活跃」) by default; the funnel can switch it to **Created** (「创建时间」) or **Last message** (「最近发消息」). The latter counts only messages you send, so an agent working or agents messaging each other never move a Session up; Sessions on a machine that has not been upgraded sort by creation time. While the pointer is over the Session list, existing Sessions keep their places (their contents still update) and the list reorders once the pointer leaves. Archiving a parent archives its child Sessions too, except those running or waiting for you; to archive only the parent, pick **Archive only this Session** (「只归档这个会话（子会话留着）」) from its context menu. Right-click a Workspace and pick **Archive Sessions idle for 7 days…** (「归档 7 天没动静的会话…」), uncheck any you want to keep, and confirm; click **Undo** (「撤销」) or press `mod+Z` within 3 seconds to bring the whole batch back.
- **Annotate a selection**: Select text in an agent reply and click **「批注并加入对话」** on the floating bar. Write a note (optional), then press `⌘/Ctrl+Enter` or click **「加入对话」**: the quote and note wait above the composer and go out with your next message. To ask about the passage on its own, click **「在侧栏对话中提问」**.

![Subagent session tree and isolated Worktree branches](../assets/shots/subagents.png)

### Sending, Queuing, and Steering

The composer at the bottom supports:

- **Quick inputs**: Type `/` to list agent slash commands and skills, `@` to reference workspace files or Discussion Room participants, or `#` to delegate to an agent or reference a Session (it shows in the composer as the agent's icon and a colored name). Paste or upload images and file attachments directly. Use the bottom-left controls to switch models (`⌘/Ctrl+Shift+M`), cycle permission modes (`⌘/Ctrl+Shift+A`), or toggle plan mode.
- Select **Refresh models** (「刷新模型」) beside the model search box to have the current Node probe its agents and models again. You can keep using the cached list during the refresh. On Android, the same action appears beside 「AI 智能体」 in a new Session and under 「模型与参数」 in the Session menu.
- When the Codex catalog offers **Persistent** for GPT-6.3 Astra, choose it under reasoning effort (「思考力度」) to let Codex work through a multi-stage task. Select a regular effort such as Medium to exit. Persistent mode can use more of your allowance.
- **Queuing**: While a Turn is running, the composer prompts **Continue typing (Enter to queue, Alt+Enter to steer immediately)** (「继续输入（回车排队，Alt+Enter 立即插话）」). Press `Enter` to add your message to the **Queued** (「排队中」) list above the composer; queued items send sequentially once the current Turn finishes. You can edit, remove, or click **Steer now** (「立即插话」) on any queued item.
- **Mid-turn steering**: If an agent starts drifting or needs extra constraints, press `Alt+Enter` or click **Steer** (「插话」). Drivers with native steering (Claude Code, Codex, and Discussion Rooms) inject your instruction directly into the running Turn without aborting it; other drivers automatically cancel the current Turn and re-send immediately.
- **Stopping a Turn**: Press `Esc` while focused in the composer to stop immediately; when focus is elsewhere, press `Esc` twice within 1.5 seconds.

### Approvals and Questions

Whenever an agent requests an **Approval** (to run a command or edit files), asks multi-choice **questions**, or waits for confirmation on a **plan**, the prompt docks directly above the composer:

- Approval cards display **Approval required: …** (「需要批准：…」) and **Waiting for your approval** (「等待你的批准」), with buttons to deny, always allow, or allow once. Multiple pending requests can be cycled left and right.
- When focus is outside the composer, press `Enter` to allow once or `Esc` to deny.
- Multi-question cards step through each question with **Next** (「下一题」) and finish with **Submit** (「提交」).

---

## Terminals and Native Agent CLIs

You can open a real interactive shell on any remote Node at any time:

- On desktop and at `/native/`, choose a machine and Workspace on **New Session** (「新会话」), then click **Open right panel** (「打开右侧面板」) in the upper right. The panel shares the Workspace's terminals with the Session workbench and the IDE's bottom panel. Press `` Ctrl+` `` to toggle the panel and `` Ctrl+Shift+` `` to create a terminal.
- Use the Workspace menu in the left sidebar or the **Terminal** (「终端」) button on the Web home page (`/`) to open a standalone terminal. It appears under its Workspace in the left sidebar.
- **tmux persistence**: If `tmux` is installed on the Node host, Trizano places terminals inside a dedicated Node tmux session. Long builds, log tails, and interactive programs survive browser disconnects and automatic Node upgrades and reattach automatically. (Without `tmux`, terminals exit when the Node daemon restarts.)
- **Native agent CLI**: To drop into an agent's own TUI, select **Open native CLI in terminal** (「在终端打开原版 CLI」) from the Session header menu or sidebar context menu. The Node opens a new terminal running that agent's interactive command.
- Select **Upload image** (「上传图片」) in the terminal toolbar, paste an image, or drop one onto the terminal. Trizano uploads the image to the current Node's temporary attachment directory and inserts its path at the prompt. Add any instructions and press Enter to submit. The Node cleans up these images at startup once they are over a day old.

---

## Right Workbench, Files, Git Diff, and Review

On wide viewports, the top-right header includes the workbench toggle (`⌘/Ctrl+\`) and the `+N −M` diff badge. The workbench defaults to one column and can split into up to two side-by-side columns across 7 pane types:

| Pane | Shortcut | Purpose |
|---|---|---|
| **Background Tasks** (「后台任务」) | `⌘/Ctrl+Shift+B` | Inspect and stop background commands/tasks spawned by agents |
| **Terminal** (「终端」) | `` Ctrl+` `` | Remote Node shells and native CLIs (stays alive when switching tabs) |
| **Git** (「Git」) | `⌘/Ctrl+Shift+G` | Diffs, staging, commits/pushes, Worktrees, and commit graph |
| **Files** (「文件」) | `⌘/Ctrl+Shift+E` | Browse directory tree, edit files inline, and save (`⌘/Ctrl+S`) |
| **Side Chat** (「侧栏对话」) | `⌘/Ctrl+Shift+K` | Ask follow-up questions using a snapshot of the main conversation |
| **Services** (「服务」) | `⌘/Ctrl+Shift+V` | Auto-discovered dev server ports on the Node; open or stop in one click |
| **Browser** (「浏览器」) | `⌘/Ctrl+Alt+W` | Preview dev pages and capture visual annotations (stays alive across tab switches) |

Find side chats in the history menu on the right of their main conversation. The first send captures a snapshot, including the visible part of a reply in progress. Snapshots use up to 16,000 bytes and prioritize recent turns. Click **快照 · 第 N 轮** to see what was included. Follow-ups use the same snapshot. Click **+** for a fresh snapshot or clear **带上主会话快照** to ask independently.

A side chat inherits the workspace, worktree, model settings, read-only policy, and attached notes and plans. Selected excerpts accompany the question. You can quote answers back into the main conversation. Deleting the main conversation moves its side chats to the archive.

### Files, Git Diff, and Worktrees

- **File browsing and editing**: Press `⌘/Ctrl+P` to fuzzy-jump to any Workspace file. In a Session's **Files** (「文件」) pane, files open in a lightweight read-only preview by default—click **Edit** (「编辑」) in the tab bar to switch to the built-in editor (files with unsaved edits open directly in the editor), while IDE mode opens directly for editing. The built-in editor supports syntax highlighting, saving (`⌘/Ctrl+S`), and quoting selected lines into the composer. Markdown files open rendered by default with a tab-bar toggle (and **Toggle Markdown Preview** / 「切换 Markdown 预览」 in the command palette) to switch between preview and source; PDF files render natively on desktop with on-demand Range loading, page jump, zoom (`⌘/Ctrl +`/`-`/`0`), paging keys (`PageUp`/`PageDown`/`Home`/`End`/`Space`), text selection & copy (drag or double-click, `⌘/Ctrl+C` or right-click), in-document search (`⌘/Ctrl+F`, case-sensitive toggle, non-blocking batch scan), collapsible outline sidebar (「目录」), internal/external links (including plain-text URLs), and in-pane password unlock for encrypted PDFs (and use the browser's built-in viewer on web), while `.docx` files open on desktop in a native continuous view (headings, lists, tables, images, tracked changes and comments, with selection across paragraphs; the browser build keeps its embedded page), and `.xlsx` / `.xlsm` files open on desktop as a read-only grid (sheet tabs at the bottom, copy a block of cells; up to 100,000 rows by 256 columns a sheet). A file that cannot be shown offers opening with the local default app on desktop, or a download on web. Text files larger than 1 MiB open in a read-only streaming viewer (fetching 256 KiB ranges on demand, with start/end/percentage jumps and live tailing at EOF) in both the file preview and IDE. In the desktop app, file menus also offer **Open with default app** (「用本机默认程序打开」), **Reveal in folder** (「在本机文件夹中显示」), and **Open with…** (「打开方式…」, Windows only); files on remote nodes open from a local temporary copy.
- **Web addresses open as links**: Web addresses in inline code (such as `127.0.0.1:47994`, `localhost:5733`, or `github.com/...`) open as URLs instead of file references. Loopback addresses point at the node, so in a session they open in the built-in browser pane; in the desktop IDE window the port is forwarded first and the page opens in the system browser.
- **Git pane**: Provides three views—**Changes** (「变更」), **Worktrees** (「Worktrees」), and **Commit Graph** (「提交图」). Under **Changes**, filter by **All uncommitted changes** (「未提交的全部改动」), **Staged** (「已暂存」), **Unstaged** (「未暂存」), **Branch** (「分支」), **Pending review** (「待审阅」), or **Recent commits** (「最近的提交」). Stage or unstage by file or hunk, click **Discard changes in file** (「放弃此文件改动」), write a commit message, and click **Commit** (「提交」) (`⌘/Ctrl+Enter`) and push.
- **Line-level code annotations**: Click the comment button beside any diff line, type your note, and click **Add annotation** (「加入批注」). Annotations queue above the composer and are sent with file paths and line numbers on your next message.
- **Worktrees and Commit Graph**: To have two agents work on separate features in the same repository concurrently, pick a dedicated Git Worktree when creating a Session. The **Worktrees** and **Commit Graph** views show every Worktree, branch topology, dirty status, and attached active Sessions. Click any Worktree to inspect its diff, start a Session there, click **Return to this session's worktree** (「回到本会话的 worktree」), or safely prune Worktrees that have no unarchived Sessions.

![Git commit graph and Worktree view with agent badges](../assets/shots/git-graph.png)

### Editing and reviewing in the IDE

Opening source from the file tree, search or a definition shows the full editing context. To compare versions, choose **Review this file** (「审阅此文件」) or select a file under **Pending Review** (「待审阅」). Review compares the directory baseline with saved files. The same directory can contain edits from several sessions and scripts.

![Review baseline vs. Git staging area](../assets/review-vs-git-en.svg)

- **One change**. Select a hunk and choose **Keep this change** (「保留此处」) or **Restore this change** (「还原此处」) in the bottom bar. With focus in the review, use `J` / `K` to move forward or back and `Y` / `N` to keep or restore. **Restore with reason** (「还原并说明原因」) also puts a reference in the composer.
- **One file**. The file header and row menu offer **Keep file** (「保留本文件」) and **Restore file** (「还原本文件」). These resolve the remaining changes and preserve earlier decisions. Review advances to the next pending file. Use the bottom arrows to skip a file. The directory menu shows the file count for batch operations.
- **Resume editing**. Choose **Edit in source** (「在源码中编辑」) to jump to the code. Save a draft and continue or skip that file. The node carries independent manual edits into the baseline and asks for confirmation before restoring overlapping edits.
- **Undo**. Keeping updates the review baseline. Restoring writes to disk and can delete newly added files. Git staging is managed in Source Control. **Undo last** (「撤销上次」) returns to the original location. Each directory retains its latest decision until another decision, a node restart or a baseline reset. If the files change again, review them first.

---

## IDE Mode and Multi-Session Splits

### IDE Mode

![Built-in Monaco IDE workbench mode](../assets/shots/ide.png)

Click **IDE ↗** (「IDE ↗」) in the top-right Session header to switch to a VS Code–style engineering layout:

- Left activity bar with five views: **Explorer** (「资源管理器」), **Search** (「搜索」), **Pending Review** (「待审阅」), **Source Control** (「源代码管理」), and **Extensions** (「扩展」);
- Tabbed Monaco code editor in the center with a collapsible terminal drawer below;
- Docked agent conversation pane on the right so you can steer the agent while reading code;
- Layout and editor preferences are editable via the settings dialog or directly in JSON via **Open settings.json** (「打开 settings.json」) (or the command palette).

On desktop, **Open with** (「打开方式」) in the session header lists compatible editors registered to open links on your computer. Pick one to open the session’s working directory and set it as your preferred editor. Return to Trizano after installing an editor to refresh the list. You can also change the preference in **Settings → Editor**. In a browser, choose the editor manually.

#### Send code to an agent in the native IDE

Select code and press `⌘/Ctrl+L` to quote it, or choose **Annotate and add to chat** (「批注并加入对话」) to include a note. In a review diff, quote lines from either side. In **Problems**, choose **Quote diagnostic and request a fix** (「引用诊断并请求修复」) to include the diagnostic, location and document version.

Hover over a quote above the composer to read the original text. Click its filename to return to the source. You can edit the note, remove the quote or move it to another session in the same workspace. In an existing session, you can also move it to the side chat. When sending across worktrees, check the source and execution directories shown above the composer. Quotes capture the selection, including unsaved edits. File tools read from disk. If a quote is marked stale, check the source and select it again as needed.

Quotes travel with the first message too. If the session opens but its first turn fails, check the timeline and the draft saved in that session. If the creation result is unknown, check recent conversations before retrying. During a turn, you can queue a message or steer the agent. The composer shows when the driver accepts a steer. The model may still be processing earlier input. For agents that need to stop first, the status shows when the resend is waiting, starts or fails.

#### Review changes in the native IDE

Open the IDE from a session to see its execution directory at the top of the agent panel. The main checkout and each worktree have independent tabs, unsaved edits and review lists. With an older node, choose **Return to session to preview worktree files** (「返回会话，只读查看工作树文件」) for read-only access.

**Pending Review** has three tabs.

- **Directory** (「目录」) compares the current files on disk with the review baseline. Accept or reject changes here. If HEAD has moved, choose **Rebuild baseline** (「重建基线」) and confirm to use the current files as the new baseline. This clears the directory’s pending list and removes the option to restore the old baseline by rejecting changes.
- **Turn tools** (「本轮工具」) lists files reported by tools in the session’s latest turn. Open a file or use **Quote for follow-up** (「引用追问」) to add its location to the composer.
- **Turn history** (「轮次历史」) lets you pick a turn and a file to see a read-only diff between its start and end checkpoints. This interval can include manual edits and writes by concurrent tasks. The view flags later changes and explains when a turn is still running or a checkpoint is missing.

#### Search and colors in the native IDE

Press `⌘/Ctrl+P` to find a file by name, then click or press Enter to open it. In Search, click a matching line to select the text in the editor. Choose **Search workspace symbols** (「搜索工作区符号」) or press `⌘/Ctrl+T` on desktop to find classes, methods and fields. The outline under Explorer groups members by class. If the Java outline reports a missing jdtls, click its status for setup instructions and check the JDK requirement for that release on the node. You can also carry the symbol name into text search to find references.

Open **Settings → IDE → Open settings.json** and press `Ctrl+Space` to see keys available at the cursor. Comments and trailing commas are supported. Save to apply changes on this device. Use `[java]`, `[go]` or `[typescript]` to override global values for one language. Remove the group to inherit global values again. Font sizes range from 8 to 40. Line height is in pixels, with 0 for automatic spacing. Disable `editor.detectIndentation` to enforce a fixed indentation width.

The code color settings show a live preview. Editors, diffs and code blocks in conversations share global syntax colors. In `settings.json`, choose `default`, `soft` or `plain` and use `[scheme name]` for overrides that apply only to that scheme.

```jsonc
{
  "trizano.editor.colorScheme": "soft",
  "editor.tokenColorCustomizations": {
    "comments": { "foreground": "#829487", "fontStyle": "italic" },
    "[soft]": { "properties": "#879BB5" }
  },
  "workbench.colorCustomizations": { "editor.selectionBackground": "#6285A344" },
  "editor.fontSize": 16,
  "editor.lineHeight": 24,
  "[java]": {
    "editor.detectIndentation": false,
    "editor.tabSize": 4,
    "editor.formatOnSave": true,
    "editor.tokenColorCustomizations": { "types": "#649C99" }
  },
  "[markdown]": { "editor.wordWrap": "on" }
}
```

The supported token keys are `comments`, `strings`, `keywords`, `numbers`, `types`, `functions`, `variables` and the Trizano extension `properties`. Use a hex color or an object with `foreground` and `fontStyle` (`bold`, `italic` or `bold italic`). Press `Ctrl+Space` inside `workbench.colorCustomizations` to find cursor, line number, search match, indent guide and diagnostic colors. `editor.bracketPairColorization.enabled` controls bracket coloring.

Top-level keys also include `vim.enabled`, `editor.languageServices.enabled`, `diffEditor.layout` (`unified` or `split`) and `terminal.integrated.*`. Saving validates the entire document. If a value is invalid, the editor names the offending key and keeps the last applied settings.

### Multi-Session Splits

In the standard wide conversation view (viewport width ≥ 900px, non-mobile), the main area supports up to **4 panes** in arbitrary split arrangements:

- **Menu and shortcuts**: Open the **…** menu in a pane's top-right corner and choose **Split right** (「向右分屏」, `⌘/Ctrl+Alt+D`), **Split down** (「向下分屏」, `⌘/Ctrl+Alt+Shift+D`), or **Close pane** (「关闭面板」, `⌘/Ctrl+Alt+X`), or right-click a Session in the sidebar and choose **Open in right split** (「在右侧分屏打开」).
- **Drag to split**: Drag any Session from the sidebar into the main area—dropping on the outer 25% of any edge previews and creates a split in that direction; dropping in the center replaces the target pane.
- **Deduplication and persistence**: Clicking a Session that is already open in another pane moves focus there instead of opening a duplicate. Split layout and divider ratios persist locally across reloads.

---

## Dev Server Preview and Web Annotations

When building web apps on a remote host, you do not need to set up manual SSH port forwarding:

1. Open the **Services** (「服务」) pane in the right workbench. The Node automatically scans listening dev-server ports (labeled with process name and Workspace). Click **Open** (「打开」) to preview or **Stop** (「停止」) to terminate the process.
2. The page opens inside the **Browser** (「浏览器」) pane:
   - **Web client**: The Node launches headless Chromium on demand and streams the viewport to your browser, with mobile/tablet/desktop viewport toggles.
   - **Desktop app**: Remote loopback dev servers are tunneled to the matching local port on your machine for native rendering and lower-latency interaction.
3. Click **Annotate** (「批注」) in the browser toolbar to enter visual annotation mode:
   - **Click an element** or **drag to box-select a region**, type your feedback, and click **Add annotation** (「添加批注」).
   - **Hold Space** whenever you need to click buttons, scroll, or navigate normally; release Space to return to annotation mode.
   - Annotations queue above the composer with element selectors and cropped screenshots (you can strip screenshots or remove items individually) and are sent with your next prompt.

---

## Machine Monitoring and Usage Analytics

![Machine topology and live host metrics](../assets/shots/machines.png)

- **Machines** (「机器节点」): Click **Machines** (「机器节点」) in the sidebar. The top half shows the live topology (`This device → Hub → Nodes`, including WSL distros nested under remote Windows hosts) and online status. Select any online Node to view per-core **CPU**, **Memory**, **Network** up/down throughput graphs, **Disk** mount availability, and process counts. To add, edit, or remove hosts, click **Manage machines** (「管理机器」) in the top-right (same as **Settings → Machines** / 「设置 → 机器」).
- **Usage** (「用量统计」): Click **Usage** (「用量统计」) in the sidebar. The top card displays **Account quota** (「账号额度」) (remaining subscription window percentage and reset time per agent account). Below it are token totals, estimated cost, **Daily trend** (「每日趋势」), and **Per-model breakdown** (「按模型明细」) across **24 hours** (「24 小时」), **7 days** (「7 天」), **30 days** (「30 天」), and **All** (「全部」), with Node/agent filters, **Custom pricing** (「自定义价格」) overrides, and **Export CSV** (「导出 CSV」).
- **Agent process pooling** (「智能体进程合用」): Under **Settings → Agents** (「设置 → 智能体」) on Web and Desktop (not configurable on Android), each machine has an **Agent process pooling** setting that lets multiple **Antigravity** or **Codex** sessions share one background process to save memory. Choose **None** (「不合用」, one process per session), **Same repository (default)** (「同一个仓库（默认）」, sessions in the same Git repo and its worktrees share a process; non-Git folders share only the same folder), or **All** (「全部」, all eligible sessions on that machine share a process). Changes apply to newly started agent processes.
  - **Sandbox impact**: Antigravity's sandbox is shared across sessions in the same process—two Antigravity sessions sharing a process can read and write each other's directories (for example across worktrees of the same repo by default, or across projects under **All**). Read-only sessions never share a process with writable sessions. Codex keeps sandboxing isolated per session even when sharing a process. Pick **None** if you need strict per-session sandbox isolation for Antigravity.

---

## Fork, Edit & Withdraw, and Importing Local Sessions

- **Fork**: Want to test a different approach from an earlier point without losing your current thread? Hover a historical reply and click the fork icon (branching a new Session from Turn N). The original Session stays intact.
- **Edit and withdraw messages**: Hover the first user message of any Turn (or long-press it on Android) and click **Edit** (「编辑」). Its text and attachments return to the bottom composer with an **Editing Turn N message · Cancel** (「正在编辑第 N 轮的消息 · 取消」) banner above it, and all later messages dim in the timeline. Nothing takes effect until you send—sending discards that Turn and everything after it (you can also edit while a Turn is running, in which case sending stops the active Turn first):
  - If the dropped Turns modified files, a dialog lists the affected files with **Revert files** (「回退文件」, default on Enter), **Keep files** (「不回退文件」), and **Cancel** (「取消」).
  - Clearing the text and attachments before sending withdraws the message (asking once to confirm). Editing and resending when only the latest Turn is dropped and no files need reverting runs directly without a dialog.
  - **Stop to withdraw**: Pressing Stop while the agent is still only thinking—before any reply text or tool calls—discards the Turn and puts the message straight back into the composer.
  - **ACP agents**: ACP agents such as Antigravity (`agy`) and OpenCode do not support native mid-session truncation. Editing or withdrawing to a middle Turn opens a new session and rebuilds context from the earlier transcript (explained in the dialog), and stopping mid-session does not auto-withdraw.
- Click **Import session** (「导入会话」) in the upper right of **New Session** (「新会话」). The Web home page and Android app label this button 「导入本机会话」. The Node scans the current Workspace for sessions from Claude Code, Codex and ACP agents such as OpenCode and Antigravity. Click **Import and take over** (「导入并接管」) to load the history and continue in Trizano.
  - Hermes uses the node’s active profile. Gateways that support the session picker also list CLI and TUI conversations created in the same working directory. For a session with no recorded directory, run `hermes --resume <session-id>` in the original terminal.

---

## Notifications

- **Web and Desktop**: Whenever any Session awaits an approval, finishes a Turn, or encounters an error, Trizano fires OS notifications, optional sound alerts, in-app toasts, and tab-title / Dock / taskbar badges according to your settings. Closing the desktop window only hides it to the system tray; the app keeps delivering notifications, badges, and a dynamic list of waiting sessions in the tray menu, and clicking a tray entry or notification brings the window back and jumps straight to that Session.
- **Android**: Because Trizano does not rely on Google Play Services (GMS), signing in starts a lightweight foreground service (persistent status bar entry: **Connected to hub** / 「已连接 hub」) to hold the event stream open. When the app is backgrounded, approvals and Turn completions raise instant notifications. **Approval notifications include inline Deny / Allow actions** so you can approve directly from the notification shade (allowing requires unlocking the device); handling an approval on any client immediately clears the notification everywhere.
- **IM channels**: Add them under **Settings → Connections → Notification channels** (「通知渠道」). The hub sends them itself, so no client needs to be open.
  - **Every kind of channel is a plugin**: pick one when adding a channel. The first time an official plugin is used, the hub downloads it from the plugin release of its own version (tagged `notify-v<version>`, published apart from the installers) and checks it against that release's SHA256SUMS. Offline, drop the matching `trizano-notify-<name>_<os>_<arch>` file into `<data dir>/plugins/<version>/`. Third-party plugins are added by their executable path under **Custom plugins** at the bottom of the page.
  - **What is sent**: each channel picks which notices it sends (waiting for you, completed, failed) and how many seconds a prompt waits first, so one you answer at your desk is never sent. Delegated child sessions, archived sessions and turns you stopped yourself are skipped.
  - **Telegram**: create a bot with @BotFather and paste its token. Behind a firewall, set an http, https or socks5 proxy or a relay URL under **Advanced**. Save, click **Bind**, and send the shown `/bind 123456` to the bot. Tool approvals and single-choice questions come with buttons; quote a notice to send a follow-up. A prompt handled elsewhere turns into “已处理” (handled).
  - **Feishu / Lark**: create a self-built app on the Feishu Open Platform with the bot capability; grant `im:message`, `im:message:send_as_bot` and reading direct messages; choose the long connection for both event and callback subscriptions and add `im.message.receive_v1` and card actions; publish a version, then paste the App ID and App Secret and bind with `/bind`. For Lark, set the platform URL to `https://open.larksuite.com`. It works like Telegram, with cards.
  - **WeChat**: turn on ClawBot in WeChat on your phone, save the channel, click **Scan to bind** and scan the code with WeChat; when the phone shows a number, enter it on the page. After binding, write ClawBot one message to open the notice window. To approve, quote the notice and reply with the option's number (like `1`). WeChat lets a bot write only within 24 hours of your last message, about 10 messages per window; you get a reminder before it closes. Notices while the window is closed go to the **fallback channel** you chose, and you get a summary when you write again. If the login expires, click **Scan again**.
  - **Webhook**: send-only. Presets cover Server酱 (WeChat), Feishu group bots, WeCom group bots, DingTalk group bots (with signing) and ntfy; the custom preset takes headers and a body template whose placeholders `{{kind}} {{title}} {{body}} {{location}} {{url}}` become escaped JSON string content.
  - A bot only listens to the person who bound it; turn off **Accept buttons and replies** to make it notify only. Channels live on the current entry only, so don't enable one bot on two entries. Notices pass through the platform's servers.

---

## Client Comparison

All three clients connect to the same Hub and share the same real-time state:

| Capability | Desktop App | Browser (Web) | Android |
|---|---|---|---|
| Messaging, queuing, steering, Discussion Rooms | ✅ | ✅ | ✅ |
| Approvals & question prompts | ✅ | ✅ | ✅ (including notification-shade actions) |
| Session Fork & import local session | ✅ | ✅ | ✅ |
| Message edit & withdraw | ✅ | ✅ | ✅ |
| Interactive terminal & "Open native CLI" | ✅ | ✅ | ❌ |
| Files & Git Diff | ✅ Edit & commit | ✅ Edit & commit | Read-only view |
| Review baseline (Accept/Reject) & Worktrees management | ✅ | ✅ | ❌ |
| IDE mode & multi-session splits (up to 4 panes) | ✅ | ✅ | ❌ |
| Dev server preview & web annotations | ✅ Local port tunnel | ✅ Headless Chromium stream | ✅ Local WebView + touch annotations |
| Machine monitoring & usage analytics | ✅ | ✅ | ✅ |
| Auth & multi-entry automatic failover | Device key · ✅ Auto-failover | Passkey · Single origin | Biometric device key · ✅ Auto-failover |
| Standalone local endpoint (zero-server mode) | ✅ | — (can open local desktop web URL) | ❌ |
| Background presence & OS notifications | ✅ System tray + badges | While tab is open | ✅ Foreground service (no GMS) |

**Which client to pick**:
- **Desktop App** for daily coding and multi-machine work: dedicated window, standalone mode, multi-entry failover, and local-port dev server preview.
- **Browser (Web)** when working from another machine or without installing software: open your HTTPS URL, sign in with your passkey, and access nearly every desktop feature.
- **Android** when away from your desk: no GMS dependency, direct notification-shade approvals, quick diff checks, and live host metrics.

---

## Keyboard Shortcuts

In the table below, `mod` is `⌘` (Command) on macOS and `Ctrl` on Windows/Linux. Press `⌘/Ctrl+/` at any time to open the built-in shortcut reference.

| Category | Shortcut | Action |
|---|---|---|
| **General** | `mod+K` / `/` | Open command palette |
| | `mod+P` | Fuzzy jump to Workspace file |
| | `mod+B` | Toggle left sidebar |
| | `mod+O` | Open Workspace in preferred external editor |
| | `mod+,` | Open Settings |
| | `mod+/` | Show keyboard shortcuts |
| **Sessions** | `mod+Shift+O` | New Session |
| | `mod+Alt+[` / `mod+Alt+]` | Previous / next Session |
| | `mod+F` | Search within Session |
| **Right Workbench** | `mod+\` | Toggle right workbench |
| | `` Ctrl+` `` | Open Terminal pane (`` Ctrl+Shift+` `` new terminal) |
| | `mod+Shift+E` | Open Files pane |
| | `mod+Shift+G` | Open Git pane |
| | `mod+Shift+B` | Open Background Tasks pane |
| | `mod+Shift+K` | Open Side Chat pane |
| | `mod+Shift+V` | Open Services pane |
| | `mod+Alt+W` | Open Browser pane |
| | `mod+Alt+E` | Maximize / restore active pane |
| | `mod+Alt+B` | Close all workbench panes |
| **Splits & Editing** | `mod+Alt+D` | Split right |
| | `mod+Alt+Shift+D` | Split down |
| | `mod+Alt+X` | Close active split pane |
| | `mod+S` | Save current file |
| | `mod+R` | Run current file script |
| | `Alt+←` / `Alt+→` | Navigate back / forward to previous edit location |
| **Composer & Approvals** | `mod+Shift+M` | Open model picker |
| | `mod+Shift+A` | Cycle permission mode |
| | `mod+Shift+S` | Stash current draft |
| | `Alt+Enter` | Steer running Turn immediately |
| | `Esc` (in composer) / double `Esc` (outside) | Stop current Turn |
| | `Enter` / `Esc` (pending approval, focus outside composer) | Allow once / Deny |
