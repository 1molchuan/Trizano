import { XIcon } from "lucide-react";

import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";
import { dismissToast, useToastStore, type ToastTone } from "~/state/toast";

const DOT: Record<ToastTone, string> = {
  info: "bg-info",
  success: "bg-success",
  warning: "bg-warning",
  error: "bg-destructive",
};

/**
 * Under the header's right end, as t3code places them: over the composer they
 * would hide the send button. On session views (where `[data-work-rail]` is
 * mounted) `--toaster-right` shifts them clear of the work rail from md up.
 */
export function Toaster() {
  const toasts = useToastStore((s) => s.toasts);
  return (
    <div className="pointer-events-none fixed inset-x-4 top-[calc(var(--workspace-topbar-height)+--spacing(2))] z-50 mx-auto flex max-w-90 flex-col gap-2 sm:left-auto sm:w-80 md:right-(--toaster-right)">
      {toasts.map((t) => (
        <div
          key={t.id}
          className="pointer-events-auto flex items-start gap-3 rounded-xl border border-border bg-popover px-4 py-3 text-popover-foreground shadow-lg/5"
          role="status"
        >
          <span className={cn("mt-1.5 size-2 shrink-0 rounded-full", DOT[t.tone])} />
          <div className="min-w-0 flex-1">
            <p className="font-medium text-sm">{t.title}</p>
            {t.description && <p className="mt-0.5 break-words text-muted-foreground text-xs">{t.description}</p>}
          </div>
          {t.action && (
            <Button
              size="xs"
              variant="outline"
              onClick={() => {
                t.action!.run();
                dismissToast(t.id);
              }}
            >
              {t.action.label}
            </Button>
          )}
          <button
            type="button"
            className="mt-0.5 text-muted-foreground hover:text-foreground"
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
