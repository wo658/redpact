import { EmptyMessage } from "@openai/apps-sdk-ui/components/EmptyMessage";
import { CircleAlert, Inbox, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// StateMessage stands in for content that is not there: an empty list
// ("Nothing to review") or a failure ("Could not load the report"), with
// what to do about it. It is the SDK's EmptyMessage with the app's icons.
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
  return (
    <div className="state">
      <EmptyMessage fill="static">
        <EmptyMessage.Icon size={heading === 1 ? "md" : "sm"} color={kind === "error" ? "danger" : "secondary"}>
          <Icon aria-hidden="true" />
        </EmptyMessage.Icon>
        <EmptyMessage.Title>
          <H style={{ font: "inherit" }}>{title}</H>
        </EmptyMessage.Title>
        {description && <EmptyMessage.Description>{description}</EmptyMessage.Description>}
        {action && <EmptyMessage.ActionRow>{action}</EmptyMessage.ActionRow>}
      </EmptyMessage>
    </div>
  );
}
