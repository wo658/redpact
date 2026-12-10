import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import { CircleAlert, CircleCheck, CircleX, Clock, History, KeyRound, Repeat, TriangleAlert, type LucideIcon } from "lucide-react";
import { createElement } from "react";
import type { StateTone } from "../model/inbox";

// The SDK Badge color for each tone: red only for what blocks a merge, blue
// for work under way, grey for the rest, as macOS draws status.
export const badgeColor = {
  pass: "secondary",
  fail: "danger",
  warn: "secondary",
  run: "info",
  info: "secondary",
  idle: "secondary",
} as const satisfies Record<StateTone, string>;

// Each state's icon, as the design draws it beside the word. A word not
// listed has none; work under way spins instead.
const icons: Record<string, LucideIcon> = {
  Passed: CircleCheck,
  Exited: CircleCheck,
  Ready: CircleCheck,
  "New failure": CircleX,
  Failed: CircleX,
  Down: CircleX,
  Flaky: Repeat,
  "Did not finish": TriangleAlert,
  "CLI missing": CircleAlert,
  "Not signed in": KeyRound,
  Queued: Clock,
};

export function badgeIcon(label: string): LucideIcon | undefined {
  if (icons[label]) {
    return icons[label];
  }
  if (/^Exit -?\d+$/.test(label)) {
    return CircleAlert;
  }
  if (/^Fails on .+ too$/.test(label)) {
    return History;
  }
  return undefined;
}

// StateBadge names where work stands; work under way spins.
export function StateBadge({ label, tone }: { label: string; tone: StateTone }) {
  const icon = tone === "run" ? undefined : badgeIcon(label);
  return (
    <Badge color={badgeColor[tone]} variant="soft" size="sm" className="state-badge">
      {tone === "run" && <LoadingIndicator aria-hidden="true" />}
      {icon && createElement(icon, { className: "state-badge-icon", "aria-hidden": true })}
      <span>{label}</span>
    </Badge>
  );
}

// StateDot is the same tone as an 8px dot, for the sidebar.
export function StateDot({ label, tone }: { label: string; tone: StateTone }) {
  return <span className={`state-dot tone-${tone}`} role="img" aria-label={label} />;
}
