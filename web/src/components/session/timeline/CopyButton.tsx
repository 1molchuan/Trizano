import { CheckIcon, CopyIcon } from "lucide-react";

import { Button } from "~/components/ui/button";
import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";

export function CopyButton({ text, label = "复制" }: { text: string; label?: string }) {
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  return (
    <Button variant="ghost" size="icon-xs" aria-label={isCopied ? "已复制" : label} onClick={() => copyToClipboard(text)}>
      {isCopied ? <CheckIcon className="size-3" /> : <CopyIcon className="size-3" />}
    </Button>
  );
}
