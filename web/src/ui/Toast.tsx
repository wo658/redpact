import { ArrowRight, X } from "lucide-react";
import { createPortal } from "react-dom";
import { createContext, useContext, type ReactNode, useEffect, useEffectEvent, useState } from "react";

export interface ToastAction {
  href: string;
  label: string;
}

const ToastHost = createContext<HTMLDivElement | null>(null);

export function ToastRegion({ children }: { children: ReactNode }) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  return (
    <ToastHost.Provider value={host}>
      {children}
      <div
        ref={setHost}
        role="region"
        aria-label="Notifications"
        className="fixed bottom-4 right-4 z-50 flex max-h-[calc(100dvh-2rem)] max-w-[calc(100vw-2rem)] flex-col items-end gap-2 overflow-y-auto"
      />
    </ToastHost.Provider>
  );
}

interface ToastProps {
  text?: ReactNode;
  title?: string;
  description?: ReactNode;
  actions?: ReactNode;
  color?: "info" | "warning" | "danger" | "success";
  action?: ToastAction;
  // persist keeps it up until it is dismissed, for what stays true.
  persist?: boolean;
  onDone?: () => void;
}

export function Toast({ text, title, description, actions, color, action, persist, onDone }: ToastProps) {
  const host = useContext(ToastHost);
  const [dismissed, setDismissed] = useState(false);
  function dismiss() {
    setDismissed(true);
    onDone?.();
  }
  const done = useEffectEvent(dismiss);
  const [hover, setHover] = useState(false);
  const [focus, setFocus] = useState(false);
  useEffect(() => {
    if (dismissed || hover || focus || persist) {
      return;
    }
    const timer = setTimeout(() => done(), 5000);
    return () => clearTimeout(timer);
  }, [dismissed, hover, focus, persist]);
  if (dismissed || !host) {
    return null;
  }
  return createPortal(
    <div
      className="flex w-fit max-w-full sm:max-w-md shrink-0 items-center gap-2 rounded-lg bg-fg px-3 py-2 text-xs text-bg shadow-lg"
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onFocus={() => setFocus(true)}
      onBlur={() => setFocus(false)}
    >
      <div role={color === "danger" ? "alert" : "status"} aria-label={title} className="min-w-0 break-words">
        {title && <strong>{title}</strong>}
        {text}
        {description && <div>{description}</div>}
        {actions}
      </div>
      {action && (
        <a
          href={action.href}
          aria-label={action.label}
          title={action.label}
          className="inline-flex size-7 items-center justify-center rounded"
          onClick={dismiss}
        >
          <ArrowRight size={16} aria-hidden="true" />
        </a>
      )}
      <button
        type="button"
        onClick={dismiss}
        aria-label="Dismiss notification"
        className="inline-flex size-7 shrink-0 items-center justify-center"
      >
        <X size={14} aria-hidden="true" />
      </button>
    </div>,
    host,
  );
}
