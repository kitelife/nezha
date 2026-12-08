import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { Glass } from "glisse";

import { CheckIcon, CloseIcon, InfoIcon, WarningIcon } from "./icons";

export type ToastKind = "success" | "error" | "warning" | "info";

interface ToastItem {
  id: number;
  kind: ToastKind;
  text: string;
}

interface ToastApi {
  show: (kind: ToastKind, text: string) => void;
}

const ToastContext = createContext<ToastApi | null>(null);

const iconOf: Record<ToastKind, ReactNode> = {
  success: <CheckIcon />,
  error: <CloseIcon />,
  warning: <WarningIcon />,
  info: <InfoIcon />,
};

function ToastCard({ item, onDone }: { item: ToastItem; onDone: (id: number) => void }) {
  return (
    <Glass className={`toast toast-${item.kind}`}>
      <span className="toast-icon">{iconOf[item.kind]}</span>
      <span className="toast-text">{item.text}</span>
      <button type="button" className="toast-close" aria-label="关闭" onClick={() => onDone(item.id)}>
        <CloseIcon />
      </button>
    </Glass>
  );
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const next = useRef(0);

  const remove = useCallback((id: number) => {
    setItems((all) => all.filter((item) => item.id !== id));
  }, []);

  const show = useCallback(
    (kind: ToastKind, text: string) => {
      const id = ++next.current;
      setItems((all) => [...all, { id, kind, text }]);
      window.setTimeout(() => remove(id), kind === "error" ? 5000 : 3200);
    },
    [remove],
  );

  return (
    <ToastContext.Provider value={{ show }}>
      {children}
      <div className="toast-stack" role="status" aria-live="polite">
        {items.map((item) => (
          <ToastCard key={item.id} item={item} onDone={remove} />
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastApi {
  const toast = useContext(ToastContext);
  if (!toast) throw new Error("useToast must be used within a ToastProvider");
  return toast;
}
