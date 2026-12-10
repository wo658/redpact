import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { ArrowRight, CircleCheck, CircleX, Info, TriangleAlert, X } from "lucide-react";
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
      <div ref={setHost} role="region" aria-label="Notifications" className="toast-region" />
    </ToastHost.Provider>
  );
}

interface ToastProps {
  text?: ReactNode;
  title?: string;
  description?: ReactNode;
  actions?: ReactNode;
  color?: "info" | "warning" | "danger" | "success";
  // busy spins in place of the mark while the work it reports is under way.
  busy?: boolean;
  action?: ToastAction;
  // persist keeps it up until it is dismissed, for what stays true.
  persist?: boolean;
  onDone?: () => void;
}

// Each kind's mark. Only a failure is red; news is blue, the rest grey. A
// toast with no kind confirms something done.
const marks = {
  danger: { icon: CircleX, tone: "fail" },
  warning: { icon: TriangleAlert, tone: "idle" },
  success: { icon: CircleCheck, tone: "idle" },
  info: { icon: Info, tone: "run" },
} as const;

export function Toast({ text, title, description, actions, color, busy, action, persist, onDone }: ToastProps) {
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
  const mark = marks[color ?? "success"];
  return createPortal(
    <div
      className="toast"
      data-color={color ?? "none"}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onFocus={() => setFocus(true)}
      onBlur={() => setFocus(false)}
    >
      <span className={`toast-mark tone-${mark.tone}`} aria-hidden="true">
        {busy ? <LoadingIndicator className="toast-spin" /> : <mark.icon className="icon" />}
      </span>
      <div role={color === "danger" ? "alert" : "status"} aria-label={title} className="toast-body">
        {title && <strong className="toast-title">{title}</strong>}
        {text && <span className={title ? "toast-text" : "toast-title"}>{text}</span>}
        {description && <div className="toast-text">{description}</div>}
        {actions && <div className="toast-actions">{actions}</div>}
      </div>
      {action && (
        <a href={action.href} aria-label={action.label} title={action.label} className="toast-btn" onClick={dismiss}>
          <ArrowRight aria-hidden="true" />
        </a>
      )}
      <button type="button" onClick={dismiss} aria-label="Dismiss notification" className="toast-btn">
        <X aria-hidden="true" />
      </button>
    </div>,
    host,
  );
}
