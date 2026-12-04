import { NodeKind } from "@molchuan/proto/hub/v1/node";

import { keysLabel } from "~/lib/keybindings";
import { defaultEditorHost, EDITORS } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { useAppStore } from "~/state/store";

import { SettingSelect, SettingSwitch, TextField } from "./controls";
import { useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

export function EditorSettings() {
  const online = useOnlineNodes();
  return (
    <>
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
      <SettingsSection title="外部编辑器">
        <SettingsRow
          id="editor"
          title="首选编辑器"
          description={`标题栏的“在 … 中打开”、${keysLabel("mod+o")} 和各处菜单默认用它。`}
          setting="editor"
          control={
            <SettingSelect
              setting="editor"
              options={EDITORS.map((e) => ({
                value: e.id,
                label: (
                  <span className="flex items-center gap-2">
                    <e.icon className="size-4" />
                    {e.title}
                  </span>
                ),
              }))}
            />
          }
        />
      </SettingsSection>
      <SettingsSection id="editor-hosts" title="SSH 主机">
        {online.length === 0 ? <SettingsEmpty>没有在线的机器</SettingsEmpty> : online.map((id) => <HostRow key={id} nodeId={id} />)}
      </SettingsSection>
    </>
  );
}

function HostRow({ nodeId }: { nodeId: string }) {
  const node = useAppStore((s) => s.nodes[nodeId]!.node);
  const hosts = useSetting("editorHosts");
  const save = (host: string) => {
    const { [nodeId]: _, ...rest } = hosts;
    setSetting("editorHosts", host ? { ...rest, [nodeId]: host } : rest);
  };
  return (
    <SettingsRow
      id={`editor-host-${nodeId}`}
      title={node.title}
      description={
        node.kind === NodeKind.REVERSE
          ? `${node.title} 通过节点主动接入连接到 Hub，没有默认 SSH 地址；如果本机能经内网或 Tailscale SSH 到它，请在此填 SSH 主机名或 user@host。`
          : node.wslDistro
            ? `${node.title} 在 WSL 分发 ${node.wslDistro} 里：在它所在的 Windows 上用 VS Code 的 WSL 扩展打开；别的设备上，填这台设备的 SSH 配置里能直接连到这个分发的主机名或 user@host。`
            : `这台设备的 SSH 配置里连到 ${node.title} 的主机名或 user@host。VS Code 需要装 Remote-SSH 扩展。`
      }
      control={
        <TextField
          value={hosts[nodeId] ?? ""}
          onCommit={save}
          placeholder={
            node.kind === NodeKind.REVERSE
              ? "未配置（主动接入节点）"
              : node.wslDistro && !node.sshHost
                ? `本机 WSL ${node.wslDistro}`
                : (defaultEditorHost(node) ?? "本机")
          }
          aria-label={`${node.title} 的 SSH 主机`}
        />
      }
    />
  );
}
