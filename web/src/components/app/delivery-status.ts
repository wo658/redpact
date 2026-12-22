import type { Delivery } from "@/api/generated/evidence";
import type { View } from "@/api/generated/report";

const phases = {
  none: { label: "", mode: "idle" },
  queued: { label: "Queued", mode: "pending" },
  merging: { label: "Merging…", mode: "pending" },
  resolving: { label: "Resolving conflicts…", mode: "pending" },
  pushing: { label: "Pushing…", mode: "pending" },
  resolved: { label: "Review resolution", mode: "review" },
  conflict: { label: "Merge conflict", mode: "retry" },
  failed: { label: "Merge failed", mode: "retry" },
  merged: { label: "Merged", mode: "settled" },
  pr_open: { label: "PR open", mode: "settled" },
} as const;

export function deliveryStatus(view: View | undefined, delivery: Delivery | undefined) {
  if (delivery?.state && delivery.state !== "none") {
    return phases[delivery.state];
  }
  switch (view?.state) {
    case "merging":
    case "merged":
    case "pr_open":
      return phases[view.state];
    case "merge_failed":
      return phases.failed;
    default:
      return phases.none;
  }
}

// mergeBlocker says why a merge cannot be asked for now, or "" when it can.
// Asking to merge is the person's decision on the report, so only the
// report's state stops it, never the last verdict: the merge manager merges
// the branch and runs the tests on the merged code itself.
export function mergeBlocker(view: View | undefined, base: string | null, branch: string, running: boolean) {
  if (!view?.summary) {
    return "Merge and Agent need a work report.";
  }
  if (view.summary.stale) {
    return "The report is out of date.";
  }
  if (view.state === "draft") {
    return "Waiting for an updated report.";
  }
  if (!branch || !base || branch === base) {
    return "No merge target available.";
  }
  if (running) {
    return "Waiting for test results.";
  }
  return "";
}
