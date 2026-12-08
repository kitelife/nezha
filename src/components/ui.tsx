import type { KeyboardEvent, ReactNode, TextareaHTMLAttributes } from "react";
import { Glass } from "glisse";

import { CheckIcon, CloseIcon } from "./icons";

interface GlassTextareaProps
  extends Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, "value" | "defaultValue" | "onChange"> {
  value: string;
  onValueChange: (value: string) => void;
  mono?: boolean;
}

export function GlassTextarea({ value, onValueChange, mono, className, ...props }: GlassTextareaProps) {
  return (
    <Glass className={`glass-textarea${className ? ` ${className}` : ""}`}>
      <textarea
        value={value}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        className={mono ? "mono" : undefined}
        {...props}
      />
    </Glass>
  );
}

export function ToolHeader({ title, hint, children }: { title: string; hint?: ReactNode; children?: ReactNode }) {
  return (
    <header className="tool-head">
      <div className="tool-head-text">
        <h1>{title}</h1>
        {hint ? <p>{hint}</p> : null}
      </div>
      {children ? <div className="tool-head-actions">{children}</div> : null}
    </header>
  );
}

export function Banner({ ok, children }: { ok: boolean; children: ReactNode }) {
  return (
    <Glass className="banner" data-tone={ok ? "ok" : "bad"}>
      <span className="banner-icon">{ok ? <CheckIcon /> : <CloseIcon />}</span>
      <span>{children}</span>
    </Glass>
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
  const activate = () => {
    if (!disabled) onClick?.();
  };
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return;
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      activate();
    }
  };
  return (
    <Glass
      interactive={!disabled}
      role="button"
      tabIndex={disabled ? -1 : 0}
      aria-disabled={disabled || undefined}
      data-disabled={disabled ? "" : undefined}
      className={`dropzone${className ? ` ${className}` : ""}`}
      onClick={activate}
      onKeyDown={onKeyDown}
      onDragOver={(event) => event.preventDefault()}
      onDrop={(event) => event.preventDefault()}
    >
      <span className="dropzone-icon">{icon}</span>
      <strong className="dropzone-title">{title}</strong>
      <span className="dropzone-hint">{hint}</span>
    </Glass>
  );
}
