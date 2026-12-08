import { useCallback, type ReactNode } from "react";

import {
  ToastStack,
  ToastStackProvider,
  useToastStack,
  type ToastType,
} from "./arc/toast-stack/toast-stack";

export type ToastKind = "success" | "error" | "warning" | "info";

interface ToastApi {
  show: (kind: ToastKind, text: string) => void;
}

export function ToastProvider({ children }: { children: ReactNode }) {
  return (
    <ToastStackProvider>
      {children}
      <ToastStack position="bottom-right" label="通知" visibleToasts={3} />
    </ToastStackProvider>
  );
}

// useToast keeps the call sites small: a kind and a message become an Arc toast.
export function useToast(): ToastApi {
  const { toast } = useToastStack();
  const show = useCallback(
    (kind: ToastKind, text: string) => {
      const type: ToastType = kind;
      toast({ type, title: text });
    },
    [toast],
  );
  return { show };
}
