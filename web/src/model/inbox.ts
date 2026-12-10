import type { InboxGroup, InboxReason, InboxReasonKind } from "../api/types";
import type { WorkTab } from "./route";

// The tones kit.css draws a state in: tone-pass, tone-fail and so on. info
// is run's color without the spinner; busy is warn's color with it. Work
// states use no grey: blue waits for a person, orange is under way, red
// blocks, yellow proves nothing, green is done and purple was never handed in.
export type StateTone = "pass" | "fail" | "warn" | "run" | "busy" | "info" | "caution" | "draft" | "idle";

export interface WorkState {
  // The state's name, for a badge or a dot's label.
  label: string;
  tone: StateTone;
  // A short word the sidebar shows beside the branch; empty when the group says enough.
  note: string;
  // The work tab that shows why.
  tab: WorkTab;
}

const states: Partial<Record<InboxReasonKind, WorkState>> = {
  review: { label: "Ready", tone: "info", note: "", tab: "report" },
  delivery_failed: { label: "Merge failed", tone: "fail", note: "", tab: "report" },
  running: { label: "Running", tone: "busy", note: "", tab: "tests" },
  queued: { label: "Queued", tone: "warn", note: "queued", tab: "tests" },
  delivering: { label: "Merging", tone: "busy", note: "Merging", tab: "report" },
  changes_requested: { label: "Sent back", tone: "warn", note: "", tab: "report" },
  agent_active: { label: "Working", tone: "warn", note: "", tab: "report" },
  no_report: { label: "No report", tone: "draft", note: "", tab: "tests" },
  not_tested: { label: "Not tested", tone: "draft", note: "", tab: "tests" },
  merged: { label: "Merged", tone: "pass", note: "", tab: "report" },
  pr_open: { label: "PR open", tone: "pass", note: "", tab: "report" },
  unsubmitted: { label: "Not submitted", tone: "draft", note: "", tab: "changes" },
};

const blocked: WorkState = { label: "Blocked", tone: "fail", note: "", tab: "tests" };
// Blocked work whose verdict is unverified: the run proves
// nothing either way, so it is not a failure. The verdict puts these reasons
// first, and has no new failure or conflict among them.
const unverified: WorkState = { label: "Unverified", tone: "caution", note: "", tab: "tests" };
const unverifiedReasons = new Set<InboxReasonKind>(["source_changed", "not_run", "not_compared", "flaky", "partial"]);
// Work in progress for a verdict's reasons: tested, but not on this code.
const stale: WorkState = { label: "Stale", tone: "warn", note: "", tab: "tests" };

// workState names where an inbox row stands, from its first reason: the
// runtime puts the reason that placed the row first.
export function workState(row: { group: InboxGroup; reasons: InboxReason[] }): WorkState {
  const first = row.reasons[0]?.kind;
  const known = first ? states[first] : undefined;
  if (known) {
    return known;
  }
  if (row.group === "blocked") {
    return first && unverifiedReasons.has(first) ? unverified : blocked;
  }
  return row.group === "in_progress" && first ? stale : states.not_tested!;
}

const groupTitles: [InboxGroup, string][] = [
  ["needs_you", "Needs you"],
  ["blocked", "Blocked"],
  ["in_progress", "In progress"],
  ["unsubmitted", "Not submitted"],
];

// workGroups are the sidebar's groups of work: the ones a person acts on or
// waits for, then branches with work Redpact never tested or heard a
// report on, such as ones made by hand. Empty and merged work is left out.
export function workGroups<T extends { group: InboxGroup }>(rows: T[]): { group: InboxGroup; title: string; rows: T[] }[] {
  return groupTitles
    .map(([group, title]) => ({ group, title, rows: rows.filter((r) => r.group === group) }))
    .filter((g) => g.rows.length > 0);
}
