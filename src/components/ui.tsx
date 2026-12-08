import type { KeyboardEvent, ReactNode } from "react";
import { Check, Loader2, X } from "lucide-react";

export function PageHeader({
  title,
  hint,
  children,
}: {
  title: string;
  hint?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <header className="page-head">
      <div className="page-head-text">
        <h1>{title}</h1>
        {hint ? <p>{hint}</p> : null}
      </div>
      {children ? <div className="page-head-actions">{children}</div> : null}
    </header>
  );
}

export function Banner({ ok, children }: { ok: boolean; children: ReactNode }) {
  return (
    <div className="banner" data-tone={ok ? "ok" : "bad"}>
      <span className="banner-icon">{ok ? <Check size={19} /> : <X size={19} />}</span>
      <span>{children}</span>
    </div>
  );
}

interface DropZoneProps {
  icon: ReactNode;
  title: ReactNode;
  hint: ReactNode;
  onClick?: () => void;
  disabled?: boolean;
  className?: string;
}

export function DropZone({ icon, title, hint, onClick, disabled, className }: DropZoneProps) {
  const onKeyDown = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      onClick?.();
    }
  };
  return (
    <button
      type="button"
      className={`dropzone${className ? ` ${className}` : ""}`}
      onClick={onClick}
      onKeyDown={onKeyDown}
      disabled={disabled}
    >
      <span className="dropzone-icon">{icon}</span>
      <strong className="dropzone-title">{title}</strong>
      <span className="dropzone-hint">{hint}</span>
    </button>
  );
}

export function Spinner({ label }: { label?: string }) {
  return (
    <span className="spinner" role="status" aria-label={label ?? "加载中"}>
      <Loader2 size={18} aria-hidden="true" />
    </span>
  );
}
