import { XIcon } from "lucide-react";

import { dismissToast, useToastStore } from "~/state/toast";

export function Toaster() {
  const toasts = useToastStore((s) => s.toasts);
  return (
    <div className="pointer-events-none fixed right-4 bottom-4 z-50 flex w-80 flex-col gap-2">
      {toasts.map((t) => (
        <div
          key={t.id}
          className="pointer-events-auto flex items-start gap-3 rounded-xl border border-border bg-popover px-4 py-3 text-popover-foreground shadow-lg/5"
          role="status"
        >
          <div className="min-w-0 flex-1">
            <p className="font-medium text-sm">{t.title}</p>
            {t.description && <p className="mt-0.5 break-words text-muted-foreground text-xs">{t.description}</p>}
          </div>
          <button
            type="button"
            className="text-muted-foreground hover:text-foreground"
            onClick={() => dismissToast(t.id)}
            aria-label="关闭"
          >
            <XIcon className="size-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
}
