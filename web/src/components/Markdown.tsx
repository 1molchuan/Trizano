import { CheckIcon, CopyIcon } from "lucide-react";
import type { ComponentProps, ReactElement } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";

import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";
import { cn } from "~/lib/utils";

type CodeElement = ReactElement<{ className?: string; children?: string }>;

/** Fenced block: language label and copy button over the scrolling code. */
function CodeBlock({ children }: ComponentProps<"pre">) {
  const code = children as CodeElement;
  const language = /language-(\S+)/.exec(code.props.className ?? "")?.[1];
  const text = String(code.props.children ?? "").replace(/\n$/, "");
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  const Icon = isCopied ? CheckIcon : CopyIcon;

  return (
    <div className="chat-markdown-codeblock">
      <div className="flex h-8 items-center justify-between ps-3.5 pe-2">
        <span className="font-mono text-2xs text-muted-foreground">{language}</span>
        <button
          aria-label={isCopied ? "已复制" : "复制代码"}
          className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          onClick={() => copyToClipboard(text)}
          type="button"
        >
          <Icon className="size-3" />
        </button>
      </div>
      <pre>{children}</pre>
    </div>
  );
}

const components: Components = { pre: CodeBlock };

/** Agent output and prompts, styled by the .chat-markdown rules in index.css. */
export function Markdown({ text, className }: { text: string; className?: string }) {
  return (
    <div className={cn("chat-markdown text-foreground", className)}>
      <ReactMarkdown components={components} remarkPlugins={[remarkGfm]}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
