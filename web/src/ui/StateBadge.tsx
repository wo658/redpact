import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import type { StateTone } from "../model/inbox";

// The SDK Badge color for each tone.
export const badgeColor = {
  pass: "success",
  fail: "danger",
  warn: "warning",
  run: "info",
  info: "info",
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

// StateDot is the same tone as a dot, for the sidebar.
export function StateDot({ label, tone }: { label: string; tone: StateTone }) {
  return (
    <span className={`tone-${tone}`} role="img" aria-label={label}>
      ●
    </span>
  );
}
