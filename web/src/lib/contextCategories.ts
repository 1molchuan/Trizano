// How the context window is spent, as the popover over the composer shows it.

import { ContextCategoryKind, type ContextCategory, type ContextFile, type ContextUsage } from "@molchuan/proto/node/v1/session";

interface Look {
  title: string;
  color: string;
  hint?: string;
}

const OTHER = "var(--ctx-other)";

const LOOKS: Record<string, Look> = {
  messages: { title: "消息", color: "var(--ctx-messages)", hint: "对话里的消息、工具调用与结果" },
  mcp_tools: { title: "MCP工具", color: "var(--ctx-mcp)", hint: "已加载的 MCP 工具定义" },
  system_tools: { title: "系统工具", color: "var(--ctx-tools)", hint: "智能体内置工具的定义" },
  system_prompt: { title: "系统提示", color: "var(--ctx-system)", hint: "智能体的系统提示" },
  skills: { title: "技能", color: OTHER, hint: "已加载的技能说明" },
  mcp_instructions: { title: "MCP 服务器说明", color: OTHER, hint: "MCP 服务器附带的使用说明" },
  memory_files: { title: "记忆文件", color: OTHER, hint: "CLAUDE.md 等记忆文件" },
  custom_agents: { title: "自定义智能体", color: OTHER },
  autocompact_buffer: { title: "自动压缩缓冲区", color: "var(--ctx-buffer)", hint: "为自动压缩预留的空间" },
  compact_buffer: { title: "自动压缩缓冲区", color: "var(--ctx-buffer)", hint: "为自动压缩预留的空间" },
  // The bar's track is the free space, so its swatch is the track's color.
  free_space: { title: "可用空间", color: "var(--ctx-track)" },
};

/** The title, color and explanation of a category; ids it does not know keep the agent's name. */
export function categoryLook(c: Pick<ContextCategory, "id" | "name">): Look {
  return LOOKS[c.id] ?? { title: c.name, color: OTHER };
}

export interface CategoryRow extends Look {
  id: string;
  tokens: number;
  /** Of the whole window, 0..1. */
  share: number;
  count: number;
  files: ContextFile[];
}

export interface Breakdown {
  used: CategoryRow[];
  /** Held back for compaction. */
  buffer: CategoryRow[];
  free: CategoryRow[];
  /** Categories holding countable things: MCP tools, memory files, skills. */
  counted: CategoryRow[];
}

/** The categories of a usage whose window is known, sorted into the popover's groups. Deferred ones are left out. */
export function breakdown(usage: ContextUsage): Breakdown {
  const size = Number(usage.windowTokens);
  const row = (c: ContextCategory): CategoryRow => ({
    ...categoryLook(c),
    id: c.id,
    tokens: Number(c.tokens),
    share: Number(c.tokens) / size,
    count: c.count,
    files: c.files,
  });
  const of = (kind: ContextCategoryKind) => usage.categories.filter((c) => c.kind === kind).map(row);
  return {
    used: of(ContextCategoryKind.USED),
    buffer: of(ContextCategoryKind.BUFFER),
    free: of(ContextCategoryKind.FREE),
    counted: usage.categories.filter((c) => c.kind !== ContextCategoryKind.DEFERRED && c.count > 0).map(row),
  };
}
