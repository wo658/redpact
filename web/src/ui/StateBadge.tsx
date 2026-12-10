import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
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

// StateBadge names where work stands; work under way spins.
export function StateBadge({ label, tone }: { label: string; tone: StateTone }) {
  return (
    <Badge color={badgeColor[tone]} variant="soft" size="sm">
      {tone === "run" && <LoadingIndicator aria-hidden="true" />}
      <span>{label}</span>
    </Badge>
  );
}

// StateDot is the same tone as an 8px dot, for the sidebar.
export function StateDot({ label, tone }: { label: string; tone: StateTone }) {
  return <span className={`state-dot tone-${tone}`} role="img" aria-label={label} />;
}
