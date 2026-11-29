"use client";

import { create } from "zustand";

import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogPopup,
  AlertDialogTitle,
} from "~/components/ui/alert-dialog";
import { Button } from "~/components/ui/button";

export interface ConfirmRequest {
  title: string;
  description?: string;
  /** The confirming button's label, e.g. "删除". */
  action: string;
  destructive?: boolean;
}

interface Pending extends ConfirmRequest {
  resolve: (yes: boolean) => void;
}

const useConfirmStore = create<{ pending: Pending | undefined }>(() => ({ pending: undefined }));

/** Asks in a dialog; true once the person confirmed. A second question answers the first with false. */
export function confirm(request: ConfirmRequest): Promise<boolean> {
  return new Promise((resolve) => {
    useConfirmStore.getState().pending?.resolve(false);
    useConfirmStore.setState({ pending: { ...request, resolve } });
  });
}

function answer(yes: boolean) {
  useConfirmStore.getState().pending?.resolve(yes);
  useConfirmStore.setState({ pending: undefined });
}

/** Where confirm's dialogs show; mounted once by the root component. */
export function ConfirmHost() {
  const pending = useConfirmStore((s) => s.pending);
  return (
    <AlertDialog open={pending !== undefined} onOpenChange={(open) => !open && answer(false)}>
      {pending && (
        <AlertDialogPopup>
          <AlertDialogHeader>
            <AlertDialogTitle>{pending.title}</AlertDialogTitle>
            {pending.description && <AlertDialogDescription>{pending.description}</AlertDialogDescription>}
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="ghost" />}>取消</AlertDialogClose>
            <Button variant={pending.destructive ? "destructive" : "default"} onClick={() => answer(true)}>
              {pending.action}
            </Button>
          </AlertDialogFooter>
        </AlertDialogPopup>
      )}
    </AlertDialog>
  );
}
