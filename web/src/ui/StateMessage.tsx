import { CircleAlert, Inbox, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// StateMessage stands in for content that is not there: an empty list
// ("Nothing to review") or a failure ("Could not load the report"), with
// what to do about it. It is drawn as the Luma design's empty state.
export function StateMessage({
  kind = "empty",
  title,
  description,
  icon,
  action,
  heading = 2,
}: {
  kind?: "empty" | "error";
  title: string;
  description?: ReactNode;
  icon?: LucideIcon;
  // Buttons, as SDK Buttons.
  action?: ReactNode;
  // The title's heading level: 1 when it stands for the whole page.
  heading?: 1 | 2 | 3;
}) {
  const Icon = icon ?? (kind === "error" ? CircleAlert : Inbox);
  const H = `h${heading}` as const;
  // As the design draws it: a 48px grey tile with a 24px icon, an 18px
  // title and one grey sentence, all centred.
  return (
    <div className="state">
      <span className="state-icon" aria-hidden="true">
        <Icon />
      </span>
      <div className="state-text">
        <H className="state-title">{title}</H>
        {description && <div className="state-desc">{description}</div>}
      </div>
      {action && <div className="state-actions">{action}</div>}
    </div>
  );
}
