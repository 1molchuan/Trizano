import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

import { cn } from "~/lib/utils";

/** Agent output and prompts, styled by the .chat-markdown rules in index.css. */
export function Markdown({ text, className }: { text: string; className?: string }) {
  return (
    <div className={cn("chat-markdown text-sm leading-relaxed text-foreground/90", className)}>
      <ReactMarkdown remarkPlugins={[remarkGfm]}>{text}</ReactMarkdown>
    </div>
  );
}
