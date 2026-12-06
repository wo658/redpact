import { messages } from "./messages";
import type { ChangeRequest, Report, ReportState, VerdictReason, VerdictState } from "../api/types";

export const reasonLabels: Record<VerdictReason, string> = {
  new_failures: "new failures",
  conflict: "merge conflict",
  schema_conflict: "schema conflict",
  perf_regression: "performance regression",
  base_moved: "base moved",
  source_changed: "source changed after the run",
  not_run: "not run",
  not_compared: "not compared with base",
  flaky: "flaky",
  partial: "not every test ran",
};

// Tone names a chip's color; ui/chips.tsx maps each to its classes.
export type Tone = "ok" | "bad" | "warn" | "info" | "plain";

export const verdictTones: Record<VerdictState, Tone> = {
  ready: "ok",
  blocked: "bad",
  stale: "warn",
  unverified: "info",
};

// A work report's states (decision 0014), in the words a reviewer reads.
export const reportStateLabels: Record<ReportState, string> = {
  draft: "Draft",
  review: "In review",
  merging: "Merging",
  merged: "Merged",
  merge_failed: "Merge failed",
  pr_open: "Pull request open",
};

export const reportStateTones: Record<ReportState, Tone> = {
  draft: "plain",
  review: "info",
  merging: "info",
  merged: "ok",
  merge_failed: "bad",
  pr_open: "ok",
};

type Stated = Pick<Report, "state" | "summary">;

// reportActions: what a person may do with a report now. The runtime accepts
// a merge only in review: merging is the decision on it. A change request
// answers a summary, so there must be one, and it is too late once the merge
// started.
export function reportActions(r: Stated): { merge: boolean; requestChanges: boolean } {
  return {
    merge: r.state === "review",
    requestChanges: r.summary !== null && r.state !== "merging" && r.state !== "merged",
  };
}

// changeRequestBody is the text to send, or null when there is nothing to
// send: the runtime refuses an empty body.
export function changeRequestBody(text: string): string | null {
  const body = text.trim();
  return body === "" ? null : body;
}

// refusalText puts the runtime's error code for a refused action in plain words.
export function refusalText(code: string): string {
  switch (code) {
    case "invalid_request":
      return messages.report.theRuntimeRefusedTheRequestTheText;
    case "not_found":
      return messages.report.thisWorktreeIsNoLongerKnownTo;
    default:
      return messages.runtimeRefused(code);
  }
}

// splitRequests: open change requests and closed ones, each newest first.
export function splitRequests(requests: ChangeRequest[]): { open: ChangeRequest[]; closed: ChangeRequest[] } {
  const newestFirst = requests.toSorted((a, b) => b.id - a.id);
  return { open: newestFirst.filter((r) => r.open), closed: newestFirst.filter((r) => !r.open) };
}

export function fileStats(files: Report["facts"]["files"]): string {
  if (files.changed === 0) {
    return "No files changed";
  }
  return files.changed === 1 ? "1 file changed" : `${files.changed} files changed`;
}
