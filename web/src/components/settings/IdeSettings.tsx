import { useMatches, useNavigate, useParams } from "@tanstack/react-router";
import { ArrowUpRightIcon } from "lucide-react";

import { projectsByRecency } from "~/components/ide/ProjectPicker";
import { ideLink } from "~/components/ide/route";
import { Button } from "~/components/ui/button";
import { IDE_SETTINGS_URI } from "~/lib/ideSettings";
import { panes, wsKey } from "~/state/panes";
import { useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

import { SettingSegmented, SettingSelect, SettingSwitch } from "./controls";
import { useCloseSettings } from "./navigation";
import { SettingsRow, SettingsSection } from "./SettingsSection";

export function IdeSettings() {
  const openSettingsJson = useOpenSettingsJson();

  return (
    <>
      <SettingsSection
        title="工作台布局"
        action={
          <Button variant="outline" size="xs" onClick={openSettingsJson}>
            打开 settings.json
            <ArrowUpRightIcon className="size-3.5" />
          </Button>
        }
      >
        <SettingsRow
          id="ide-activity-bar-location"
          title="活动栏位置"
          description="资源管理器、搜索、源代码管理等视图图标的摆放位置。"
          setting="ideActivityBarLocation"
          control={
            <SettingSelect
              setting="ideActivityBarLocation"
              options={[
                { value: "top", label: "顶部横排" },
                { value: "default", label: "左侧竖栏" },
                { value: "hidden", label: "隐藏" },
              ]}
            />
          }
        />
        <SettingsRow
          id="ide-side-bar-location"
          title="主侧栏位置"
          description="主侧栏与智能体对话栏的左右排布。"
          setting="ideSideBarLocation"
          control={
            <SettingSegmented
              setting="ideSideBarLocation"
              options={[
                { value: "left", label: "左侧" },
                { value: "right", label: "右侧" },
              ]}
            />
          }
        />
        <SettingsRow
          id="ide-status-bar-visible"
          title="显示状态栏"
          description="在 IDE 窗口底部显示机器状态、分支与编辑器信息。"
          setting="ideStatusBarVisible"
          control={<SettingSwitch setting="ideStatusBarVisible" aria-label="显示状态栏" />}
        />
        <SettingsRow
          id="ide-menu-bar-visibility"
          title="菜单栏显示"
          description="顶栏文件、编辑、查看等菜单的显示方式。"
          setting="ideMenuBarVisibility"
          control={
            <SettingSelect
              setting="ideMenuBarVisibility"
              options={[
                { value: "classic", label: "常规" },
                { value: "compact", label: "紧凑" },
                { value: "hidden", label: "隐藏" },
              ]}
            />
          }
        />
        <SettingsRow
          id="ide-aux-default-visible"
          title="默认显示对话栏"
          description="打开 IDE 窗口时默认展开智能体对话栏。"
          setting="ideAuxDefaultVisible"
          control={<SettingSwitch setting="ideAuxDefaultVisible" aria-label="默认显示对话栏" />}
        />
        <SettingsRow
          id="ide-panel-default-visible"
          title="默认显示终端面板"
          description="打开 IDE 窗口时默认展开底部终端面板。"
          setting="idePanelDefaultVisible"
          control={<SettingSwitch setting="idePanelDefaultVisible" aria-label="默认显示终端面板" />}
        />
      </SettingsSection>
      <SettingsSection title="内置编辑器">
        <SettingsRow
          id="editor-tab-size"
          title="缩进宽度"
          description="每个制表位对应的空格数。文件已有缩进时按文件自己的来，这里只在看不出来时生效。"
          setting="editorTabSize"
          control={
            <SettingSelect
              setting="editorTabSize"
              options={([2, 4, 8] as const).map((n) => ({ value: n, label: `${n} 格` }))}
            />
          }
        />
        <SettingsRow
          id="editor-insert-spaces"
          title="使用空格缩进"
          description="按 Tab 键时插入空格，关闭则插入制表符。同样只在看不出文件用哪种缩进时生效。"
          setting="editorInsertSpaces"
          control={<SettingSwitch setting="editorInsertSpaces" aria-label="使用空格缩进" />}
        />
        <SettingsRow
          id="editor-minimap"
          title="小地图"
          description="在编辑器右侧显示代码缩略图。"
          setting="editorMinimap"
          control={<SettingSwitch setting="editorMinimap" aria-label="小地图" />}
        />
        <SettingsRow
          id="editor-sticky-scroll"
          title="粘性滚动"
          description="滚动时在顶部固定当前所在的作用域标题。"
          setting="editorStickyScroll"
          control={<SettingSwitch setting="editorStickyScroll" aria-label="粘性滚动" />}
        />
      </SettingsSection>
    </>
  );
}

function useOpenSettingsJson() {
  const navigate = useNavigate();
  const params = useParams({ strict: false });
  const inIde = useMatches({ select: (ms) => ms.some((m) => m.routeId.startsWith("/ide")) });
  const close = useCloseSettings();

  return () => {
    const state = useAppStore.getState();
    const nodeId = params.node;
    if (inIde && nodeId && params.workspace) {
      const workspaceName = `workspaces/${params.workspace}`;
      panes.showFile(wsKey(nodeId, workspaceName), IDE_SETTINGS_URI);
      close();
      return;
    }
    if (nodeId && params.session) {
      const sessionName = `sessions/${params.session}`;
      const session = state.nodes[nodeId]?.sessions[sessionName];
      if (session) {
        panes.showFile(wsKey(nodeId, session.workspace), IDE_SETTINGS_URI);
        void navigate(ideLink(nodeId, session.workspace, sessionName));
        return;
      }
    }
    const recent = projectsByRecency(state.nodes, state.nodeOrder)[0];
    if (recent) {
      panes.showFile(wsKey(recent.nodeId, recent.workspace.name), IDE_SETTINGS_URI);
      void navigate(ideLink(recent.nodeId, recent.workspace.name));
      return;
    }
    toast("请先打开一个项目", "添加至少一个工作区后，即可在 IDE 中编辑 settings.json。");
  };
}
