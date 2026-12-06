import { uiCopy } from "./copy";
import type { ReportState, Verdict, VerdictState } from "../api/types";
import { reasonLabels, reportStateLabels, reportStateTones, verdictTones, type Tone } from "../model/report";

const tone: Record<Tone, string> = {
  ok: "bg-ok-bg text-ok",
  bad: "bg-bad-bg text-bad",
  warn: "bg-warn-bg text-warn",
  info: "bg-info-bg text-info",
  plain: "bg-surface-2 text-muted",
};

// The same tones as a solid dot, where a chip does not fit.
export const dotTone: Record<Tone, string> = {
  ok: "bg-ok",
  bad: "bg-bad",
  warn: "bg-warn",
  info: "bg-info",
  plain: "bg-muted",
};

function Chip({ t, children, title }: { t: Tone; children: React.ReactNode; title?: string }) {
  return (
    <span
      title={title}
      className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium ${tone[t]}`}
    >
      {children}
    </span>
  );
}

export function VerdictChip({ verdict }: { verdict: Verdict | null }) {
  if (!verdict) {
    return <Chip t="plain">no verdict</Chip>;
  }
  const reasons = verdict.reasons.map((r) => reasonLabels[r]).join(", ");
  return (
    <Chip t={verdictTones[verdict.state]} title={reasons || undefined}>
      {verdict.state}
    </Chip>
  );
}

// CommitVerdict: the verdict of the run that tested a commit's code (0014).
export function CommitVerdict({ state }: { state: VerdictState }) {
  return (
    <Chip t={verdictTones[state]} title={uiCopy.chips.verdictOfTheRunOnThisCommits}>
      {state}
    </Chip>
  );
}

// ReportChip: where a work report stands (0014), next to a verdict.
export function ReportChip({ state }: { state: ReportState }) {
  return (
    <Chip t={reportStateTones[state]} title={uiCopy.chips.workReport}>
      {reportStateLabels[state]}
    </Chip>
  );
}
