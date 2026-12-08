import { uiCopy } from "./copy";
import type { ReportState, VerdictState } from "../api/types";
import { reportStateLabels, reportStateTones, verdictTones, type Tone } from "../model/report";

const tone: Record<Tone, string> = {
  ok: "bg-ok-bg text-ok",
  bad: "bg-bad-bg text-bad",
  warn: "bg-warn-bg text-warn",
  info: "bg-info-bg text-info",
  plain: "bg-surface-2 text-muted",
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

// CommitVerdict: the verdict of the run that tested a commit's code.
export function CommitVerdict({ state }: { state: VerdictState }) {
  return (
    <Chip t={verdictTones[state]} title={uiCopy.chips.verdictOfTheRunOnThisCommits}>
      {state}
    </Chip>
  );
}

// ReportChip: where a work report stands, next to a verdict.
export function ReportChip({ state }: { state: ReportState }) {
  return (
    <Chip t={reportStateTones[state]} title={uiCopy.chips.workReport}>
      {reportStateLabels[state]}
    </Chip>
  );
}
