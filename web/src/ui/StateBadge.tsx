import { Badge } from "@openai/apps-sdk-ui/components/Badge";
import { LoadingIndicator } from "@openai/apps-sdk-ui/components/Indicator";
import type { StateTone } from "../model/inbox";

// The SDK Badge color for each tone.
export const badgeColor = {
  pass: "success",
  fail: "danger",
  warn: "warning",
  run: "info",
  busy: "warning",
  info: "info",
  // The SDK has no yellow badge: kit.css recolors this one by its class.
  caution: "warning",
  draft: "discovery",
  idle: "secondary",
} as const satisfies Record<StateTone, string>;

// StateBadge names where work stands; work under way spins.
export function StateBadge({ label, tone }: { label: string; tone: StateTone }) {
  return (
    <Badge color={badgeColor[tone]} variant="soft" size="sm" className={`badge-${tone}`}>
      {(tone === "run" || tone === "busy") && <LoadingIndicator aria-hidden="true" />}
      <span>{label}</span>
    </Badge>
  );
}

// StateDot is the same tone as a dot, for the sidebar. It takes the solid
// shade: the text shades are too dark to tell red from orange at dot size.
export function StateDot({ label, tone }: { label: string; tone: StateTone }) {
  return (
    <span className={`state-dot dot-${tone}`} role="img" aria-label={label}>
      ●
    </span>
  );
}
